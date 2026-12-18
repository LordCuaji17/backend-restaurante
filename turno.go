package main

import (
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type AnticipoResumenTurno struct {
	ID           int     `json:"id"`
	EventoID     int     `json:"evento_id"`
	EventoTitulo string  `json:"evento_titulo"`
	Monto        float64 `json:"monto"`
	MetodoPago   string  `json:"metodo_pago"`
	Estado       string  `json:"estado"`
	Nota         string  `json:"nota"`
	Fecha        string  `json:"fecha"`
}

type TurnoActualResponse struct {
	OrdenesAbiertas   int                    `json:"ordenes_abiertas"`
	OrdenesPagadas    int                    `json:"ordenes_pagadas"`
	OrdenesCanceladas int                    `json:"ordenes_canceladas"`
	TotalVendido      float64                `json:"total_vendido"`
	TotalPropinas     float64                `json:"total_propinas"`
	Efectivo          ResumenMetodoPago      `json:"efectivo"`
	Tarjeta           ResumenMetodoPago      `json:"tarjeta"`
	Transferencia     ResumenMetodoPago      `json:"transferencia"`
	Comedor           ResumenMetodoPago      `json:"comedor"`
	ParaLlevar        ResumenMetodoPago      `json:"para_llevar"`
	Eventos           ResumenMetodoPago      `json:"eventos"`
	Anticipos         ResumenMetodoPago      `json:"anticipos"`
	UltimoCorte       string                 `json:"ultimo_corte"`
	Ordenes           []OrdenHistorico       `json:"ordenes"`
	AnticiposLista    []AnticipoResumenTurno `json:"anticipos_lista"`
}

type CerrarDiaRequest struct {
	Imprimir *bool `json:"imprimir"`
	Forzar   bool  `json:"forzar"`
}

type CorteResumen struct {
	ID                 int64   `json:"id"`
	Fecha              string  `json:"fecha"`
	OrdenesPagadas     int     `json:"ordenes_pagadas"`
	OrdenesCanceladas  int     `json:"ordenes_canceladas"`
	TotalVendido       float64 `json:"total_vendido"`
	TotalEfectivo      float64 `json:"total_efectivo"`
	TotalTarjeta       float64 `json:"total_tarjeta"`
	TotalTransferencia float64 `json:"total_transferencia"`
	TotalPropinas      float64 `json:"total_propinas"`
	TotalAnticipos     float64 `json:"total_anticipos"`
	CantidadAnticipos  int     `json:"cantidad_anticipos"`
}

type CorteDetalleResponse struct {
	ID                int64                  `json:"id"`
	Fecha             string                 `json:"fecha"`
	OrdenesPagadas    int                    `json:"ordenes_pagadas"`
	OrdenesCanceladas int                    `json:"ordenes_canceladas"`
	TotalVendido      float64                `json:"total_vendido"`
	TotalPropinas     float64                `json:"total_propinas"`
	Efectivo          ResumenMetodoPago      `json:"efectivo"`
	Tarjeta           ResumenMetodoPago      `json:"tarjeta"`
	Transferencia     ResumenMetodoPago      `json:"transferencia"`
	Comedor           ResumenMetodoPago      `json:"comedor"`
	ParaLlevar        ResumenMetodoPago      `json:"para_llevar"`
	Eventos           ResumenMetodoPago      `json:"eventos"`
	Anticipos         ResumenMetodoPago      `json:"anticipos"`
	ComisionTerminal  float64                `json:"comision_terminal"`
	TarjetaNeto       float64                `json:"tarjeta_neto"`
	IngresoNetoLibre  float64                `json:"ingreso_neto_libre"`
	Ordenes           []OrdenHistorico       `json:"ordenes"`
	AnticiposLista    []AnticipoResumenTurno `json:"anticipos_lista"`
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

	cfgMenu := obtenerConfigMenu(db)
	totalTarjeta := subtotal
	totalEfectivo, descEfectivo := calcularTotalCobroConDescuento(subtotal, "Efectivo", 0, cfgMenu.DescuentoEfectivoActivo)
	ticketText := formatearPrecuenta(ordenIDStr, mesa, tipoStr, cli, lineas, totalTarjeta, totalEfectivo, descEfectivo, time.Now().In(zonaMexico()))

	if err := enviarImpresionPoint("precuenta-"+ordenIDStr, ticketText); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	db.Exec("UPDATE ordenes SET estado = 'Impresa' WHERE id = ? AND estado = 'Abierta'", ordenID)

	c.JSON(http.StatusOK, gin.H{
		"mensaje":                   "Pre-cuenta enviada a la terminal",
		"total_tarjeta":             totalTarjeta,
		"total_efectivo":            totalEfectivo,
		"descuento_efectivo":        descEfectivo,
		"descuento_efectivo_activo": cfgMenu.DescuentoEfectivoActivo,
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
	var pagoTarjeta float64
	err = tx.QueryRow(`
		SELECT mesa_id, estado, COALESCE(tipo, 'Comedor'), COALESCE(cliente_nombre, ''),
		       COALESCE(metodo_pago, ''), COALESCE(pago_tarjeta, 0), corte_id
		FROM ordenes WHERE id = ? FOR UPDATE`, ordenID).Scan(
		&mesaID, &estado, &tipo, &clienteNombre, &metodoPago, &pagoTarjeta, &corteID,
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
	if strings.EqualFold(tipo, "Evento") {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "Los eventos liquidados no se pueden reabrir desde turno"})
		return
	}
	if corteID.Valid {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "Esta cuenta pertenece a un día ya cerrado y no se puede reabrir"})
		return
	}
	if strings.EqualFold(metodoPago, "Tarjeta") || strings.EqualFold(metodoPago, "Mixto") || pagoTarjeta > 0 {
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
		    pago_efectivo = 0, pago_tarjeta = 0,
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
		Ordenes:        []OrdenHistorico{},
		AnticiposLista: []AnticipoResumenTurno{},
	}

	// Las reservaciones futuras ('Reservado') no bloquean el cierre del día actual;
	// solo cuentan eventos ya iniciados ('En curso') junto con mesas y para llevar abiertas.
	database.QueryRow(`
		SELECT COUNT(*)
		FROM ordenes o
		LEFT JOIN eventos e ON e.orden_id = o.id
		WHERE o.estado IN ('Abierta', 'Impresa')
		  AND COALESCE(o.es_prueba, 0) = 0
		  AND (COALESCE(o.tipo, 'Comedor') != 'Evento' OR e.estado = 'En curso')`).Scan(&res.OrdenesAbiertas)

	var ultimoRaw string
	if database.QueryRow("SELECT COALESCE(DATE_FORMAT(MAX(fecha_cierre), '%Y-%m-%d %H:%i:%s'), '') FROM cortes_dia").Scan(&ultimoRaw) == nil && ultimoRaw != "" {
		res.UltimoCorte = formatearFechaDesdeDB(ultimoRaw, dbOffsetMin, loc)
	}

	rows, err := database.Query(`
		SELECT o.id, COALESCE(o.tipo, 'Comedor'), COALESCE(m.numero_mesa, 0),
		       COALESCE(o.cliente_nombre, ''), o.estado, COALESCE(o.metodo_pago, ''),
		       o.total, COALESCE(o.comision, 0), COALESCE(o.propina, 0),
		       COALESCE(o.pago_efectivo, 0), COALESCE(o.pago_tarjeta, 0), COALESCE(o.pago_transferencia, 0),
		       DATE_FORMAT(COALESCE(o.fecha_pago, o.fecha_creacion), '%Y-%m-%d %H:%i:%s'),
		       COALESCE(SUM(od.cantidad), 0),
		       COALESCE((SELECT SUM(a.monto) FROM evento_anticipos a WHERE a.orden_id = o.id AND a.estado IN ('Activo','Retenido')), 0)
		FROM ordenes o
		LEFT JOIN mesas m ON o.mesa_id = m.id
		LEFT JOIN orden_detalles od ON o.id = od.orden_id
		WHERE o.estado IN ('Pagada', 'Cancelada')
		  AND o.corte_id IS NULL
		  AND COALESCE(o.es_prueba, 0) = 0
		GROUP BY o.id, o.tipo, m.numero_mesa, o.cliente_nombre, o.estado, o.metodo_pago,
		         o.total, o.comision, o.propina, o.pago_efectivo, o.pago_tarjeta, o.pago_transferencia,
		         o.fecha_pago, o.fecha_creacion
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
			&ord.PagoEfectivo, &ord.PagoTarjeta, &ord.PagoTransferencia,
			&fechaRaw, &ord.CantidadItems, &ord.AnticiposAplicados,
		); err != nil {
			continue
		}
		ord.Fecha = formatearFechaDesdeDB(fechaRaw, dbOffsetMin, loc)

		if ord.Estado == "Pagada" {
			res.OrdenesPagadas++
			res.TotalVendido = redondearCentavos(res.TotalVendido + ord.Total)
			res.TotalPropinas = redondearCentavos(res.TotalPropinas + ord.Propina)

			efec, tarj, trans := resolverMontosPagoOrdenCompleto(ord.MetodoPago, ord.Total, ord.PagoEfectivo, ord.PagoTarjeta, ord.PagoTransferencia)
			ord.PagoEfectivo = efec
			ord.PagoTarjeta = tarj
			ord.PagoTransferencia = trans

			if tarj > 0 {
				res.Tarjeta.Cantidad++
				res.Tarjeta.Total = redondearCentavos(res.Tarjeta.Total + tarj)
			}
			if efec > 0 {
				res.Efectivo.Cantidad++
				res.Efectivo.Total = redondearCentavos(res.Efectivo.Total + efec)
			}
			if trans > 0 {
				res.Transferencia.Cantidad++
				res.Transferencia.Total = redondearCentavos(res.Transferencia.Total + trans)
			}

			switch {
			case strings.EqualFold(ord.Tipo, "Para Llevar"):
				res.ParaLlevar.Cantidad++
				res.ParaLlevar.Total = redondearCentavos(res.ParaLlevar.Total + ord.Total)
			case strings.EqualFold(ord.Tipo, "Evento"):
				res.Eventos.Cantidad++
				res.Eventos.Total = redondearCentavos(res.Eventos.Total + ord.Total)
			default:
				res.Comedor.Cantidad++
				res.Comedor.Total = redondearCentavos(res.Comedor.Total + ord.Total)
			}
		} else if ord.Estado == "Cancelada" {
			res.OrdenesCanceladas++
		}

		res.Ordenes = append(res.Ordenes, ord)
	}

	antRows, errAnt := database.Query(`
		SELECT a.id, a.evento_id, e.titulo, a.monto, a.metodo_pago, a.estado, COALESCE(a.nota, ''),
		       DATE_FORMAT(a.fecha_pago, '%Y-%m-%d %H:%i:%s')
		FROM evento_anticipos a
		JOIN eventos e ON a.evento_id = e.id
		WHERE a.corte_id IS NULL
		  AND a.estado IN ('Activo', 'Retenido')
		  AND COALESCE(a.es_prueba, 0) = 0
		ORDER BY a.id DESC`)
	if errAnt == nil {
		defer antRows.Close()
		for antRows.Next() {
			var ant AnticipoResumenTurno
			var fechaRaw string
			if antRows.Scan(&ant.ID, &ant.EventoID, &ant.EventoTitulo, &ant.Monto, &ant.MetodoPago, &ant.Estado, &ant.Nota, &fechaRaw) != nil {
				continue
			}
			ant.Fecha = formatearFechaDesdeDB(fechaRaw, dbOffsetMin, loc)
			res.AnticiposLista = append(res.AnticiposLista, ant)
			res.Anticipos.Cantidad++
			res.Anticipos.Total = redondearCentavos(res.Anticipos.Total + ant.Monto)
			res.TotalVendido = redondearCentavos(res.TotalVendido + ant.Monto)
			res.Eventos.Total = redondearCentavos(res.Eventos.Total + ant.Monto)

			switch strings.ToLower(strings.TrimSpace(ant.MetodoPago)) {
			case "tarjeta":
				res.Tarjeta.Cantidad++
				res.Tarjeta.Total = redondearCentavos(res.Tarjeta.Total + ant.Monto)
			case "transferencia":
				res.Transferencia.Cantidad++
				res.Transferencia.Total = redondearCentavos(res.Transferencia.Total + ant.Monto)
			default:
				res.Efectivo.Cantidad++
				res.Efectivo.Total = redondearCentavos(res.Efectivo.Total + ant.Monto)
			}
		}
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
	if resumen.OrdenesPagadas == 0 && resumen.OrdenesCanceladas == 0 && resumen.Anticipos.Cantidad == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "No hay cuentas ni anticipos en el turno actual para cerrar el día"})
		return
	}

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	ins, err := tx.Exec(`
		INSERT INTO cortes_dia (
			ordenes_pagadas, ordenes_canceladas, total_vendido,
			total_efectivo, total_tarjeta, total_transferencia,
			total_propinas, total_anticipos, cantidad_anticipos
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		resumen.OrdenesPagadas, resumen.OrdenesCanceladas, resumen.TotalVendido,
		resumen.Efectivo.Total, resumen.Tarjeta.Total, resumen.Transferencia.Total,
		resumen.TotalPropinas, resumen.Anticipos.Total, resumen.Anticipos.Cantidad,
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

	if _, err := tx.Exec(`
		UPDATE evento_anticipos
		SET corte_id = ?
		WHERE corte_id IS NULL
		  AND estado IN ('Activo', 'Retenido')
		  AND COALESCE(es_prueba, 0) = 0`, corteID); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron cerrar los anticipos del turno"})
		return
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar el cierre del día"})
		return
	}

	var ticketErr string
	if imprimir {
		ticketText := formatearTicketCorteDia(corteID, ResumenCorteTicket{
			OrdenesPagadas:     resumen.OrdenesPagadas,
			OrdenesCanceladas:  resumen.OrdenesCanceladas,
			TotalVendido:       resumen.TotalVendido,
			EfectivoCant:       resumen.Efectivo.Cantidad,
			EfectivoTotal:      resumen.Efectivo.Total,
			TarjetaCant:        resumen.Tarjeta.Cantidad,
			TarjetaTotal:       resumen.Tarjeta.Total,
			TransferenciaCant:  resumen.Transferencia.Cantidad,
			TransferenciaTotal: resumen.Transferencia.Total,
			ComedorTotal:       resumen.Comedor.Total,
			ParaLlevarTotal:    resumen.ParaLlevar.Total,
			EventosTotal:       resumen.Eventos.Total,
			AnticiposCant:      resumen.Anticipos.Cantidad,
			AnticiposTotal:     resumen.Anticipos.Total,
			TotalPropinas:      resumen.TotalPropinas,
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

func parsearFechaDesdeDB(rawFecha string, dbOffsetMin int, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	dbLoc := time.FixedZone("DB", dbOffsetMin*60)
	t, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(rawFecha), dbLoc)
	if err != nil {
		return time.Now().In(loc)
	}
	return t.In(loc)
}

func consultarDetalleCorte(database *sql.DB, corteID int64) (CorteDetalleResponse, time.Time, error) {
	loc := zonaMexico()
	dbOffsetMin := obtenerOffsetDBMinutos(database)

	res := CorteDetalleResponse{
		Ordenes:        []OrdenHistorico{},
		AnticiposLista: []AnticipoResumenTurno{},
	}

	var fechaRaw string
	err := database.QueryRow(`
		SELECT id, DATE_FORMAT(fecha_cierre, '%Y-%m-%d %H:%i:%s'),
		       COALESCE(ordenes_pagadas, 0), COALESCE(ordenes_canceladas, 0),
		       COALESCE(total_vendido, 0), COALESCE(total_efectivo, 0),
		       COALESCE(total_tarjeta, 0), COALESCE(total_transferencia, 0),
		       COALESCE(total_propinas, 0), COALESCE(total_anticipos, 0),
		       COALESCE(cantidad_anticipos, 0)
		FROM cortes_dia
		WHERE id = ?`, corteID).Scan(
		&res.ID, &fechaRaw,
		&res.OrdenesPagadas, &res.OrdenesCanceladas,
		&res.TotalVendido, &res.Efectivo.Total,
		&res.Tarjeta.Total, &res.Transferencia.Total,
		&res.TotalPropinas, &res.Anticipos.Total,
		&res.Anticipos.Cantidad,
	)
	if err != nil {
		return res, time.Time{}, err
	}

	fechaCierre := parsearFechaDesdeDB(fechaRaw, dbOffsetMin, loc)
	res.Fecha = fechaCierre.Format("02/01/2006 15:04")

	rows, err := database.Query(`
		SELECT o.id, COALESCE(o.tipo, 'Comedor'), COALESCE(m.numero_mesa, 0),
		       COALESCE(o.cliente_nombre, ''), o.estado, COALESCE(o.metodo_pago, ''),
		       o.total, COALESCE(o.comision, 0), COALESCE(o.propina, 0),
		       COALESCE(o.pago_efectivo, 0), COALESCE(o.pago_tarjeta, 0), COALESCE(o.pago_transferencia, 0),
		       DATE_FORMAT(COALESCE(o.fecha_pago, o.fecha_creacion), '%Y-%m-%d %H:%i:%s'),
		       COALESCE(SUM(od.cantidad), 0),
		       COALESCE(SUM(od.subtotal), 0),
		       COALESCE((SELECT SUM(a.monto) FROM evento_anticipos a WHERE a.orden_id = o.id AND a.estado IN ('Activo','Retenido')), 0)
		FROM ordenes o
		LEFT JOIN mesas m ON o.mesa_id = m.id
		LEFT JOIN orden_detalles od ON o.id = od.orden_id
		WHERE o.corte_id = ?
		  AND o.estado IN ('Pagada', 'Cancelada')
		  AND COALESCE(o.es_prueba, 0) = 0
		GROUP BY o.id, o.tipo, m.numero_mesa, o.cliente_nombre, o.estado, o.metodo_pago,
		         o.total, o.comision, o.propina, o.pago_efectivo, o.pago_tarjeta, o.pago_transferencia,
		         o.fecha_pago, o.fecha_creacion
		ORDER BY o.id DESC`, corteID)
	if err != nil {
		return res, fechaCierre, err
	}
	defer rows.Close()

	for rows.Next() {
		var ord OrdenHistorico
		var fechaOrdRaw string
		if err := rows.Scan(
			&ord.ID, &ord.Tipo, &ord.NumeroMesa,
			&ord.ClienteNombre, &ord.Estado, &ord.MetodoPago,
			&ord.Total, &ord.Comision, &ord.Propina,
			&ord.PagoEfectivo, &ord.PagoTarjeta, &ord.PagoTransferencia,
			&fechaOrdRaw, &ord.CantidadItems, &ord.SubtotalMenu, &ord.AnticiposAplicados,
		); err != nil {
			continue
		}
		ord.Fecha = formatearFechaDesdeDB(fechaOrdRaw, dbOffsetMin, loc)

		if ord.Estado == "Pagada" {
			efec, tarj, trans := resolverMontosPagoOrdenCompleto(ord.MetodoPago, ord.Total, ord.PagoEfectivo, ord.PagoTarjeta, ord.PagoTransferencia)
			ord.PagoEfectivo = efec
			ord.PagoTarjeta = tarj
			ord.PagoTransferencia = trans
			if tarj > 0 {
				res.Tarjeta.Cantidad++
				ord.ComisionTerminal = redondearCentavos(tarj * tasaComisionTerminalMP)
			}
			if trans > 0 {
				res.Transferencia.Cantidad++
			}
			if efec > 0 {
				res.Efectivo.Cantidad++
				baseMenu := math.Max(0, ord.SubtotalMenu-ord.AnticiposAplicados)
				if baseMenu > 0 {
					desc := redondearCentavos(baseMenu + ord.Propina + ord.Comision - ord.Total)
					if desc > 0 {
						ord.DescuentoEfectivo = desc
					}
				}
			}
			ord.IngresoNeto = redondearCentavos(ord.Total - ord.ComisionTerminal)

			switch {
			case strings.EqualFold(ord.Tipo, "Para Llevar"):
				res.ParaLlevar.Cantidad++
				res.ParaLlevar.Total = redondearCentavos(res.ParaLlevar.Total + ord.Total)
			case strings.EqualFold(ord.Tipo, "Evento"):
				res.Eventos.Cantidad++
				res.Eventos.Total = redondearCentavos(res.Eventos.Total + ord.Total)
			default:
				res.Comedor.Cantidad++
				res.Comedor.Total = redondearCentavos(res.Comedor.Total + ord.Total)
			}
		}

		res.Ordenes = append(res.Ordenes, ord)
	}

	antRows, errAnt := database.Query(`
		SELECT a.id, a.evento_id, e.titulo, a.monto, a.metodo_pago, a.estado, COALESCE(a.nota, ''),
		       DATE_FORMAT(a.fecha_pago, '%Y-%m-%d %H:%i:%s')
		FROM evento_anticipos a
		JOIN eventos e ON a.evento_id = e.id
		WHERE a.corte_id = ?
		  AND a.estado IN ('Activo', 'Retenido')
		  AND COALESCE(a.es_prueba, 0) = 0
		ORDER BY a.id DESC`, corteID)
	if errAnt == nil {
		defer antRows.Close()
		var sumaAnt float64
		var cantAnt int
		for antRows.Next() {
			var ant AnticipoResumenTurno
			var fechaAntRaw string
			if antRows.Scan(&ant.ID, &ant.EventoID, &ant.EventoTitulo, &ant.Monto, &ant.MetodoPago, &ant.Estado, &ant.Nota, &fechaAntRaw) != nil {
				continue
			}
			ant.Fecha = formatearFechaDesdeDB(fechaAntRaw, dbOffsetMin, loc)
			res.AnticiposLista = append(res.AnticiposLista, ant)
			cantAnt++
			sumaAnt = redondearCentavos(sumaAnt + ant.Monto)
			res.Eventos.Total = redondearCentavos(res.Eventos.Total + ant.Monto)

			switch strings.ToLower(strings.TrimSpace(ant.MetodoPago)) {
			case "tarjeta":
				res.Tarjeta.Cantidad++
			case "transferencia":
				res.Transferencia.Cantidad++
			default:
				res.Efectivo.Cantidad++
			}
		}
		if res.Anticipos.Cantidad == 0 && cantAnt > 0 {
			res.Anticipos.Cantidad = cantAnt
		}
		if res.Anticipos.Total == 0 && sumaAnt > 0 {
			res.Anticipos.Total = sumaAnt
		}
	}

	res.ComisionTerminal = redondearCentavos(res.Tarjeta.Total * tasaComisionTerminalMP)
	res.TarjetaNeto = redondearCentavos(res.Tarjeta.Total - res.ComisionTerminal)
	res.IngresoNetoLibre = math.Max(0, redondearCentavos(res.Efectivo.Total+res.TarjetaNeto+res.Transferencia.Total-res.TotalPropinas))

	return res, fechaCierre, nil
}

func getCortesAnteriores(c *gin.Context) {
	limit := 50
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			if parsed > 200 {
				parsed = 200
			}
			limit = parsed
		}
	}

	loc := zonaMexico()
	dbOffsetMin := obtenerOffsetDBMinutos(db)

	rows, err := db.Query(`
		SELECT id, DATE_FORMAT(fecha_cierre, '%Y-%m-%d %H:%i:%s'),
		       COALESCE(ordenes_pagadas, 0), COALESCE(ordenes_canceladas, 0),
		       COALESCE(total_vendido, 0), COALESCE(total_efectivo, 0),
		       COALESCE(total_tarjeta, 0), COALESCE(total_transferencia, 0),
		       COALESCE(total_propinas, 0), COALESCE(total_anticipos, 0),
		       COALESCE(cantidad_anticipos, 0)
		FROM cortes_dia
		ORDER BY id DESC
		LIMIT ?`, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar los cortes anteriores"})
		return
	}
	defer rows.Close()

	cortes := []CorteResumen{}
	for rows.Next() {
		var ct CorteResumen
		var fechaRaw string
		if err := rows.Scan(
			&ct.ID, &fechaRaw,
			&ct.OrdenesPagadas, &ct.OrdenesCanceladas,
			&ct.TotalVendido, &ct.TotalEfectivo,
			&ct.TotalTarjeta, &ct.TotalTransferencia,
			&ct.TotalPropinas, &ct.TotalAnticipos,
			&ct.CantidadAnticipos,
		); err != nil {
			continue
		}
		ct.Fecha = formatearFechaDesdeDB(fechaRaw, dbOffsetMin, loc)
		cortes = append(cortes, ct)
	}

	c.JSON(http.StatusOK, cortes)
}

func getDetalleCorte(c *gin.Context) {
	corteID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || corteID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de corte inválido"})
		return
	}

	detalle, _, err := consultarDetalleCorte(db, corteID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "El corte no existe"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el detalle del corte"})
		return
	}

	c.JSON(http.StatusOK, detalle)
}

func reimprimirCorte(c *gin.Context) {
	corteID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || corteID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de corte inválido"})
		return
	}

	detalle, fechaCierre, err := consultarDetalleCorte(db, corteID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "El corte no existe"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el corte"})
		return
	}

	ticketText := formatearTicketCorteDia(corteID, ResumenCorteTicket{
		OrdenesPagadas:     detalle.OrdenesPagadas,
		OrdenesCanceladas:  detalle.OrdenesCanceladas,
		TotalVendido:       detalle.TotalVendido,
		EfectivoCant:       detalle.Efectivo.Cantidad,
		EfectivoTotal:      detalle.Efectivo.Total,
		TarjetaCant:        detalle.Tarjeta.Cantidad,
		TarjetaTotal:       detalle.Tarjeta.Total,
		TransferenciaCant:  detalle.Transferencia.Cantidad,
		TransferenciaTotal: detalle.Transferencia.Total,
		ComedorTotal:       detalle.Comedor.Total,
		ParaLlevarTotal:    detalle.ParaLlevar.Total,
		EventosTotal:       detalle.Eventos.Total,
		AnticiposCant:      detalle.Anticipos.Cantidad,
		AnticiposTotal:     detalle.Anticipos.Total,
		TotalPropinas:      detalle.TotalPropinas,
	}, fechaCierre)

	if err := enviarImpresionPoint(fmt.Sprintf("corte-%d-reimp", corteID), ticketText); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje":  "Ticket de corte enviado a la terminal",
		"corte_id": corteID,
	})
}
