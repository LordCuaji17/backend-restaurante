package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type TurnoActualResponse struct {
	OrdenesAbiertas   int               `json:"ordenes_abiertas"`
	OrdenesPagadas    int               `json:"ordenes_pagadas"`
	OrdenesCanceladas int               `json:"ordenes_canceladas"`
	TotalVendido      float64           `json:"total_vendido"`
	TotalPropinas     float64           `json:"total_propinas"`
	Efectivo          ResumenMetodoPago `json:"efectivo"`
	Tarjeta           ResumenMetodoPago `json:"tarjeta"`
	Comedor           ResumenMetodoPago `json:"comedor"`
	ParaLlevar        ResumenMetodoPago `json:"para_llevar"`
	UltimoCorte       string            `json:"ultimo_corte"`
	Ordenes           []OrdenHistorico  `json:"ordenes"`
}

type CerrarDiaRequest struct {
	Imprimir *bool `json:"imprimir"`
	Forzar   bool  `json:"forzar"`
}

func imprimirPrecuenta(c *gin.Context) {
	ordenIDStr := c.Param("id")
	ordenID, err := strconv.Atoi(ordenIDStr)
	if err != nil || ordenID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de orden inválido"})
		return
	}

	var estado string
	err = db.QueryRow("SELECT estado FROM ordenes WHERE id = ?", ordenID).Scan(&estado)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "La orden no existe"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar la orden"})
		return
	}
	if estado == "Pagada" || estado == "Cancelada" {
		c.JSON(http.StatusConflict, gin.H{"error": "No se puede imprimir pre-cuenta de una orden cerrada"})
		return
	}

	mesa, tipoStr, cli, lineas, subtotal, err := cargarDatosTicketOrden(ordenIDStr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al cargar los platillos de la orden"})
		return
	}
	if len(lineas) == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "Agrega al menos un platillo antes de imprimir la cuenta"})
		return
	}

	totalTarjeta := subtotal
	totalEfectivo, descEfectivo := calcularTotalCobro(subtotal, "Efectivo", 0)
	ticketText := formatearPrecuenta(ordenIDStr, mesa, tipoStr, cli, lineas, totalTarjeta, totalEfectivo, descEfectivo, time.Now().In(zonaMexico()))

	if err := enviarImpresionPoint("precuenta-"+ordenIDStr, ticketText); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	db.Exec("UPDATE ordenes SET estado = 'Impresa' WHERE id = ? AND estado = 'Abierta'", ordenID)

	c.JSON(http.StatusOK, gin.H{
		"mensaje":            "Pre-cuenta enviada a la terminal",
		"total_tarjeta":      totalTarjeta,
		"total_efectivo":     totalEfectivo,
		"descuento_efectivo": descEfectivo,
	})
}

func reabrirOrden(c *gin.Context) {
	ordenID, err := strconv.Atoi(c.Param("id"))
	if err != nil || ordenID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de orden inválido"})
		return
	}

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	var mesaID, corteID sql.NullInt64
	var estado, tipo, clienteNombre, metodoPago string
	err = tx.QueryRow(`
		SELECT mesa_id, estado, COALESCE(tipo, 'Comedor'), COALESCE(cliente_nombre, ''),
		       COALESCE(metodo_pago, ''), corte_id
		FROM ordenes WHERE id = ? FOR UPDATE`, ordenID).Scan(
		&mesaID, &estado, &tipo, &clienteNombre, &metodoPago, &corteID,
	)
	if err == sql.ErrNoRows {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"error": "La orden no existe"})
		return
	}
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar la orden"})
		return
	}
	if estado != "Pagada" {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "Solo se pueden reabrir cuentas pagadas"})
		return
	}
	if corteID.Valid {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "Esta cuenta pertenece a un día ya cerrado y no se puede reabrir"})
		return
	}
	if strings.EqualFold(metodoPago, "Tarjeta") {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "No se puede reabrir una cuenta ya cobrada con tarjeta"})
		return
	}

	// Recalcular el subtotal real de los platillos para no aplicar el 4% dos veces
	var subtotalReal float64
	if err := tx.QueryRow("SELECT COALESCE(SUM(subtotal), 0) FROM orden_detalles WHERE orden_id = ?", ordenID).Scan(&subtotalReal); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo recalcular el subtotal"})
		return
	}

	mesaOcupadaPorOtro := false
	mesaFinal := 0
	tipoFinal := tipo
	nombreFinal := clienteNombre
	var mesaParam interface{} = nil

	if mesaID.Valid {
		var otrasAbiertas int
		if err := tx.QueryRow("SELECT COUNT(*) FROM ordenes WHERE mesa_id = ? AND id != ? AND estado NOT IN ('Pagada', 'Cancelada')",
			mesaID.Int64, ordenID).Scan(&otrasAbiertas); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al verificar la mesa"})
			return
		}
		if otrasAbiertas == 0 {
			if _, err := tx.Exec("UPDATE mesas SET estado = 'Ocupada' WHERE id = ?", mesaID.Int64); err != nil {
				tx.Rollback()
				c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo ocupar la mesa"})
				return
			}
			mesaFinal = int(mesaID.Int64)
			mesaParam = mesaID.Int64
		} else {
			mesaOcupadaPorOtro = true
			tipoFinal = "Para Llevar"
			if strings.TrimSpace(nombreFinal) == "" {
				var numMesa int
				if tx.QueryRow("SELECT numero_mesa FROM mesas WHERE id = ?", mesaID.Int64).Scan(&numMesa) == nil && numMesa > 0 {
					nombreFinal = fmt.Sprintf("Mesa %d (Reabierta)", numMesa)
				} else {
					nombreFinal = fmt.Sprintf("Cuenta #%d (Reabierta)", ordenID)
				}
			}
		}
	}

	if _, err := tx.Exec(`
		UPDATE ordenes
		SET estado = 'Abierta', metodo_pago = NULL, comision = 0, propina = 0,
		    total = ?, mesa_id = ?, tipo = ?, cliente_nombre = ?
		WHERE id = ?`,
		subtotalReal, mesaParam, tipoFinal, nombreFinal, ordenID); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo reabrir la cuenta"})
		return
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar la reapertura"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje":               "Cuenta reabierta exitosamente",
		"orden_id":              ordenID,
		"mesa_id":               mesaFinal,
		"tipo":                  tipoFinal,
		"mesa_ocupada_por_otro": mesaOcupadaPorOtro,
	})
}

func consultarResumenTurno(database *sql.DB) (TurnoActualResponse, error) {
	loc := zonaMexico()
	dbOffsetMin := obtenerOffsetDBMinutos(database)

	res := TurnoActualResponse{
		Ordenes: []OrdenHistorico{},
	}

	database.QueryRow(`
		SELECT COUNT(*) FROM ordenes
		WHERE estado IN ('Abierta', 'Impresa') AND COALESCE(es_prueba, 0) = 0`).Scan(&res.OrdenesAbiertas)

	var ultimoRaw string
	if database.QueryRow("SELECT COALESCE(DATE_FORMAT(MAX(fecha_cierre), '%Y-%m-%d %H:%i:%s'), '') FROM cortes_dia").Scan(&ultimoRaw) == nil && ultimoRaw != "" {
		res.UltimoCorte = formatearFechaDesdeDB(ultimoRaw, dbOffsetMin, loc)
	}

	rows, err := database.Query(`
		SELECT o.id, COALESCE(o.tipo, 'Comedor'), COALESCE(m.numero_mesa, 0),
		       COALESCE(o.cliente_nombre, ''), o.estado, COALESCE(o.metodo_pago, ''),
		       o.total, COALESCE(o.comision, 0), COALESCE(o.propina, 0),
		       DATE_FORMAT(o.fecha_creacion, '%Y-%m-%d %H:%i:%s'),
		       COALESCE(SUM(od.cantidad), 0)
		FROM ordenes o
		LEFT JOIN mesas m ON o.mesa_id = m.id
		LEFT JOIN orden_detalles od ON o.id = od.orden_id
		WHERE o.estado IN ('Pagada', 'Cancelada')
		  AND o.corte_id IS NULL
		  AND COALESCE(o.es_prueba, 0) = 0
		GROUP BY o.id, o.tipo, m.numero_mesa, o.cliente_nombre, o.estado, o.metodo_pago,
		         o.total, o.comision, o.propina, o.fecha_creacion
		ORDER BY o.id DESC`)
	if err != nil {
		return res, err
	}
	defer rows.Close()

	for rows.Next() {
		var ord OrdenHistorico
		var fechaRaw string
		if err := rows.Scan(
			&ord.ID, &ord.Tipo, &ord.NumeroMesa,
			&ord.ClienteNombre, &ord.Estado, &ord.MetodoPago,
			&ord.Total, &ord.Comision, &ord.Propina,
			&fechaRaw, &ord.CantidadItems,
		); err != nil {
			continue
		}
		ord.Fecha = formatearFechaDesdeDB(fechaRaw, dbOffsetMin, loc)

		if ord.Estado == "Pagada" {
			res.OrdenesPagadas++
			res.TotalVendido += ord.Total
			res.TotalPropinas += ord.Propina

			if strings.EqualFold(ord.MetodoPago, "Tarjeta") {
				res.Tarjeta.Cantidad++
				res.Tarjeta.Total += ord.Total
			} else {
				res.Efectivo.Cantidad++
				res.Efectivo.Total += ord.Total
			}

			if strings.EqualFold(ord.Tipo, "Para Llevar") {
				res.ParaLlevar.Cantidad++
				res.ParaLlevar.Total += ord.Total
			} else {
				res.Comedor.Cantidad++
				res.Comedor.Total += ord.Total
			}
		} else if ord.Estado == "Cancelada" {
			res.OrdenesCanceladas++
		}

		res.Ordenes = append(res.Ordenes, ord)
	}

	return res, nil
}

func getTurnoActual(c *gin.Context) {
	res, err := consultarResumenTurno(db)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar las cuentas del día"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func cerrarDia(c *gin.Context) {
	var req CerrarDiaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		imprimirDefault := true
		req.Imprimir = &imprimirDefault
	}
	imprimir := true
	if req.Imprimir != nil {
		imprimir = *req.Imprimir
	}

	resumen, err := consultarResumenTurno(db)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el turno actual"})
		return
	}
	if resumen.OrdenesAbiertas > 0 && !req.Forzar {
		c.JSON(http.StatusConflict, gin.H{
			"error": fmt.Sprintf("Aún hay %d cuenta(s) abierta(s). Cóbralas o cancélalas antes de cerrar el día.", resumen.OrdenesAbiertas),
		})
		return
	}
	if resumen.OrdenesPagadas == 0 && resumen.OrdenesCanceladas == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "No hay cuentas en el turno actual para cerrar el día"})
		return
	}

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	ins, err := tx.Exec(`
		INSERT INTO cortes_dia (ordenes_pagadas, ordenes_canceladas, total_vendido, total_efectivo, total_tarjeta, total_propinas)
		VALUES (?, ?, ?, ?, ?, ?)`,
		resumen.OrdenesPagadas, resumen.OrdenesCanceladas, resumen.TotalVendido,
		resumen.Efectivo.Total, resumen.Tarjeta.Total, resumen.TotalPropinas,
	)
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo registrar el corte del día"})
		return
	}
	corteID, _ := ins.LastInsertId()

	if _, err := tx.Exec(`
		UPDATE ordenes
		SET corte_id = ?
		WHERE estado IN ('Pagada', 'Cancelada')
		  AND corte_id IS NULL
		  AND COALESCE(es_prueba, 0) = 0`, corteID); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron cerrar las órdenes del turno"})
		return
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar el cierre del día"})
		return
	}

	var ticketErr string
	if imprimir {
		ticketText := formatearTicketCorteDia(corteID, ResumenCorteTicket{
			OrdenesPagadas:    resumen.OrdenesPagadas,
			OrdenesCanceladas: resumen.OrdenesCanceladas,
			TotalVendido:      resumen.TotalVendido,
			EfectivoCant:      resumen.Efectivo.Cantidad,
			EfectivoTotal:     resumen.Efectivo.Total,
			TarjetaCant:       resumen.Tarjeta.Cantidad,
			TarjetaTotal:      resumen.Tarjeta.Total,
			ComedorTotal:      resumen.Comedor.Total,
			ParaLlevarTotal:   resumen.ParaLlevar.Total,
			TotalPropinas:     resumen.TotalPropinas,
		}, time.Now().In(zonaMexico()))
		if err := enviarImpresionPoint(fmt.Sprintf("corte-%d", corteID), ticketText); err != nil {
			ticketErr = err.Error()
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje":       "Día cerrado exitosamente",
		"corte_id":      corteID,
		"total_vendido": resumen.TotalVendido,
		"ticket_error":  ticketErr,
	})
}
