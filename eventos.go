package main

import (
	"database/sql"
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type EventoAnticipo struct {
	ID         int     `json:"id"`
	EventoID   int     `json:"evento_id"`
	Monto      float64 `json:"monto"`
	MetodoPago string  `json:"metodo_pago"`
	Estado     string  `json:"estado"`
	Nota       string  `json:"nota"`
	Fecha      string  `json:"fecha"`
}

type EventoResumen struct {
	ID                      int     `json:"id"`
	OrdenID                 int     `json:"orden_id"`
	Titulo                  string  `json:"titulo"`
	Telefono                string  `json:"telefono"`
	FechaEvento             string  `json:"fecha_evento"`
	FechaEventoISO          string  `json:"fecha_evento_iso"`
	Personas                int     `json:"personas"`
	Notas                   string  `json:"notas"`
	Estado                  string  `json:"estado"`
	EsPrueba                bool    `json:"es_prueba"`
	SubtotalConsumo         float64 `json:"subtotal_consumo"`
	TotalAnticipos          float64 `json:"total_anticipos"`
	SaldoPendiente          float64 `json:"saldo_pendiente"`
	ExcedenteAnticipo       float64 `json:"excedente_anticipo"`
	CantidadItems           int     `json:"cantidad_items"`
	AnticiposCount          int     `json:"anticipos_count"`
	DescuentoEfectivoActivo bool    `json:"descuento_efectivo_activo"`
}

type EventoDetalleResponse struct {
	ID                      int              `json:"id"`
	OrdenID                 int              `json:"orden_id"`
	Titulo                  string           `json:"titulo"`
	Telefono                string           `json:"telefono"`
	FechaEvento             string           `json:"fecha_evento"`
	FechaEventoISO          string           `json:"fecha_evento_iso"`
	Personas                int              `json:"personas"`
	Notas                   string           `json:"notas"`
	Estado                  string           `json:"estado"`
	EsPrueba                bool             `json:"es_prueba"`
	SubtotalConsumo         float64          `json:"subtotal_consumo"`
	TotalAnticipos          float64          `json:"total_anticipos"`
	SaldoPendiente          float64          `json:"saldo_pendiente"`
	ExcedenteAnticipo       float64          `json:"excedente_anticipo"`
	TotalEfectivoSaldo      float64          `json:"total_efectivo_saldo"`
	DescuentoEfectivoSaldo  float64          `json:"descuento_efectivo_saldo"`
	DescuentoEfectivoActivo bool             `json:"descuento_efectivo_activo"`
	MetodoPago              string           `json:"metodo_pago"`
	TotalLiquidado          float64          `json:"total_liquidado"`
	PagoEfectivo            float64          `json:"pago_efectivo"`
	PagoTarjeta             float64          `json:"pago_tarjeta"`
	PagoTransferencia       float64          `json:"pago_transferencia"`
	Propina                 float64          `json:"propina"`
	Items                   []ItemOrden      `json:"items"`
	Anticipos               []EventoAnticipo `json:"anticipos"`
}

type AnticipoInicialRequest struct {
	Monto            float64 `json:"monto"`
	MetodoPago       string  `json:"metodo_pago"`
	Nota             string  `json:"nota"`
	CobrarEnTerminal bool    `json:"cobrar_en_terminal"`
}

type CrearEventoRequest struct {
	Titulo         string                  `json:"titulo" binding:"required"`
	Telefono       string                  `json:"telefono"`
	FechaEvento    string                  `json:"fecha_evento" binding:"required"`
	Personas       int                     `json:"personas"`
	Notas          string                  `json:"notas"`
	EsPrueba       bool                    `json:"es_prueba"`
	AnticipoInicio *AnticipoInicialRequest `json:"anticipo_inicial"`
}

type ActualizarEventoRequest struct {
	Titulo      string `json:"titulo" binding:"required"`
	Telefono    string `json:"telefono"`
	FechaEvento string `json:"fecha_evento" binding:"required"`
	Personas    int    `json:"personas"`
	Notas       string `json:"notas"`
}

type CambiarEstadoEventoRequest struct {
	Estado string `json:"estado" binding:"required"`
}

type RegistrarAnticipoRequest struct {
	Monto            float64 `json:"monto" binding:"required"`
	MetodoPago       string  `json:"metodo_pago" binding:"required"`
	Nota             string  `json:"nota"`
	CobrarEnTerminal bool    `json:"cobrar_en_terminal"`
	Imprimir         bool    `json:"imprimir"`
}

type LiquidarEventoRequest struct {
	MetodoPago   string  `json:"metodo_pago"`
	Imprimir     bool    `json:"imprimir"`
	Propina      float64 `json:"propina"`
	MontoTarjeta float64 `json:"monto_tarjeta"`
}

type CancelarEventoRequest struct {
	AccionAnticipos string `json:"accion_anticipos"` // "retener" o "reembolsar"
}

func asegurarEsquemaEventos(database *sql.DB) {
	if _, err := database.Exec(`
		CREATE TABLE IF NOT EXISTS eventos (
			id INT AUTO_INCREMENT PRIMARY KEY,
			orden_id INT NOT NULL,
			titulo VARCHAR(120) NOT NULL,
			telefono VARCHAR(40) NOT NULL DEFAULT '',
			fecha_evento DATETIME NOT NULL,
			personas INT NOT NULL DEFAULT 0,
			notas VARCHAR(300) NOT NULL DEFAULT '',
			estado ENUM('Reservado','En curso','Liquidado','Cancelado') NOT NULL DEFAULT 'Reservado',
			es_prueba TINYINT(1) NOT NULL DEFAULT 0,
			creado_en DATETIME DEFAULT CURRENT_TIMESTAMP,
			actualizado_en DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uk_evento_orden (orden_id),
			CONSTRAINT fk_eventos_orden FOREIGN KEY (orden_id) REFERENCES ordenes(id)
		)`); err != nil {
		log.Printf("Aviso: no se pudo verificar tabla eventos: %v", err)
	}

	if _, err := database.Exec(`
		CREATE TABLE IF NOT EXISTS evento_anticipos (
			id INT AUTO_INCREMENT PRIMARY KEY,
			evento_id INT NOT NULL,
			orden_id INT NOT NULL,
			monto DECIMAL(10,2) NOT NULL,
			metodo_pago VARCHAR(20) NOT NULL,
			estado ENUM('Activo','Retenido','Reembolsado') NOT NULL DEFAULT 'Activo',
			nota VARCHAR(200) NOT NULL DEFAULT '',
			es_prueba TINYINT(1) NOT NULL DEFAULT 0,
			corte_id INT DEFAULT NULL,
			fecha_pago DATETIME DEFAULT CURRENT_TIMESTAMP,
			KEY idx_anticipos_evento (evento_id),
			KEY idx_anticipos_corte (corte_id),
			CONSTRAINT fk_anticipos_evento FOREIGN KEY (evento_id) REFERENCES eventos(id)
		)`); err != nil {
		log.Printf("Aviso: no se pudo verificar tabla evento_anticipos: %v", err)
	}
}

func normalizarMetodoAnticipo(metodo string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(metodo)) {
	case "", "efectivo":
		return "Efectivo", nil
	case "tarjeta":
		return "Tarjeta", nil
	case "transferencia":
		return "Transferencia", nil
	default:
		return "", fmt.Errorf("método de anticipo inválido (usa Efectivo, Tarjeta o Transferencia)")
	}
}

func parsearFechaEvento(raw string) (time.Time, error) {
	limpia := strings.TrimSpace(raw)
	if limpia == "" {
		return time.Time{}, fmt.Errorf("la fecha y hora del evento son obligatorias")
	}
	formatos := []string{
		"2006-01-02 15:04",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04",
		"2006-01-02T15:04:05",
		"02/01/2006 15:04",
	}
	loc := zonaMexico()
	for _, f := range formatos {
		if t, err := time.ParseInLocation(f, limpia, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("formato de fecha inválido (usa YYYY-MM-DD HH:MM)")
}

func formatearFechaEventoDisplay(isoRaw string) string {
	t, err := parsearFechaEvento(isoRaw)
	if err != nil {
		return isoRaw
	}
	return t.Format("02/01/2006 15:04")
}

// calcularSaldosEvento calcula saldo pendiente, excedente de anticipo y total en efectivo para el saldo.
func calcularSaldosEvento(subtotalConsumo, totalAnticipos float64, descuentoActivo bool) (saldoPendiente, excedenteAnticipo, totalEfectivoSaldo, descuentoEfectivoSaldo float64) {
	sub := redondearCentavos(math.Max(0, subtotalConsumo))
	ant := redondearCentavos(math.Max(0, totalAnticipos))

	if ant > sub {
		excedenteAnticipo = redondearCentavos(ant - sub)
		saldoPendiente = 0
	} else {
		saldoPendiente = redondearCentavos(sub - ant)
	}

	totEfec, descEfec := calcularTotalCobroConDescuento(saldoPendiente, "Efectivo", 0, descuentoActivo)
	return saldoPendiente, excedenteAnticipo, redondearCentavos(totEfec), redondearCentavos(descEfec)
}

// calcularLiquidacionEvento calcula los importes finales al liquidar un evento considerando anticipos previos.
func calcularLiquidacionEvento(subtotalConsumo, totalAnticipos float64, metodoPago string, propina, montoTarjetaBase float64, descuentoActivo bool) (CobroCalculado, float64, error) {
	saldoPendiente, excedente, _, _ := calcularSaldosEvento(subtotalConsumo, totalAnticipos, descuentoActivo)
	prop := redondearCentavos(math.Max(0, propina))

	if saldoPendiente <= 0 {
		if prop > 0 {
			return CobroCalculado{
				MetodoPago:  "Tarjeta",
				TotalFinal:  prop,
				PagoTarjeta: prop,
				Propina:     prop,
			}, excedente, nil
		}
		return CobroCalculado{
			MetodoPago: "Anticipo",
			TotalFinal: 0,
		}, excedente, nil
	}

	cobro, err := calcularCobroOrdenConDescuento(saldoPendiente, metodoPago, prop, montoTarjetaBase, descuentoActivo)
	if err != nil {
		return CobroCalculado{}, excedente, err
	}
	return cobro, excedente, nil
}

func construirTicketEventoData(ev EventoDetalleResponse) EventoTicketData {
	lineas := make([]LineaTicket, 0, len(ev.Items))
	for _, it := range ev.Items {
		lineas = append(lineas, LineaTicket{
			Nombre:    it.Nombre,
			Categoria: it.Categoria,
			Notas:     it.Notas,
			Cantidad:  it.Cantidad,
			Subtotal:  it.Subtotal,
		})
	}
	anticipos := make([]AnticipoTicketLinea, 0, len(ev.Anticipos))
	for _, a := range ev.Anticipos {
		if a.Estado == "Reembolsado" {
			continue
		}
		anticipos = append(anticipos, AnticipoTicketLinea{
			Monto:      a.Monto,
			MetodoPago: a.MetodoPago,
			Fecha:      a.Fecha,
		})
	}

	descLiq := 0.0
	if strings.EqualFold(ev.Estado, "Liquidado") && ev.PagoEfectivo > 0 {
		descLiq = redondearCentavos(math.Max(0, ev.SaldoPendiente+ev.Propina-ev.TotalLiquidado))
	}

	return EventoTicketData{
		EventoID:                ev.ID,
		OrdenID:                 ev.OrdenID,
		Titulo:                  ev.Titulo,
		FechaEvento:             ev.FechaEvento,
		Personas:                ev.Personas,
		Estado:                  ev.Estado,
		Lineas:                  lineas,
		SubtotalConsumo:         ev.SubtotalConsumo,
		Anticipos:               anticipos,
		TotalAnticipos:          ev.TotalAnticipos,
		SaldoPendiente:          ev.SaldoPendiente,
		ExcedenteAnticipo:       ev.ExcedenteAnticipo,
		DescuentoEfectivoActivo: ev.DescuentoEfectivoActivo,
		TotalEfectivoSaldo:      ev.TotalEfectivoSaldo,
		DescuentoEfectivoSaldo:  ev.DescuentoEfectivoSaldo,
		MetodoPagoFinal:         ev.MetodoPago,
		TotalLiquidado:          ev.TotalLiquidado,
		PagoEfectivo:            ev.PagoEfectivo,
		PagoTarjeta:             ev.PagoTarjeta,
		PagoTransferencia:       ev.PagoTransferencia,
		Propina:                 ev.Propina,
		DescuentoLiquidacion:    descLiq,
	}
}

func cargarEventoDetalle(eventoID int) (EventoDetalleResponse, error) {
	var ev EventoDetalleResponse
	var fechaEventoISO string
	var metodoPago sql.NullString
	var totalOrd, pagoEfec, pagoTarj, pagoTrans, propina float64

	err := db.QueryRow(`
		SELECT e.id, e.orden_id, e.titulo, COALESCE(e.telefono, ''),
		       DATE_FORMAT(e.fecha_evento, '%Y-%m-%d %H:%i'),
		       e.personas, COALESCE(e.notas, ''), e.estado, COALESCE(e.es_prueba, 0),
		       COALESCE(o.metodo_pago, ''), COALESCE(o.total, 0),
		       COALESCE(o.pago_efectivo, 0), COALESCE(o.pago_tarjeta, 0),
		       COALESCE(o.pago_transferencia, 0), COALESCE(o.propina, 0)
		FROM eventos e
		JOIN ordenes o ON e.orden_id = o.id
		WHERE e.id = ?`, eventoID).Scan(
		&ev.ID, &ev.OrdenID, &ev.Titulo, &ev.Telefono,
		&fechaEventoISO,
		&ev.Personas, &ev.Notas, &ev.Estado, &ev.EsPrueba,
		&metodoPago, &totalOrd,
		&pagoEfec, &pagoTarj,
		&pagoTrans, &propina,
	)
	if err != nil {
		return ev, err
	}

	ev.FechaEventoISO = fechaEventoISO
	ev.FechaEvento = formatearFechaEventoDisplay(fechaEventoISO)
	ev.Items = []ItemOrden{}
	ev.Anticipos = []EventoAnticipo{}

	if ord, errOrd := cargarOrden(ev.OrdenID); errOrd == nil {
		ev.Items = ord.Items
	}

	var subtotalConsumo float64
	for _, it := range ev.Items {
		subtotalConsumo = redondearCentavos(subtotalConsumo + it.Subtotal)
	}
	ev.SubtotalConsumo = subtotalConsumo

	loc := zonaMexico()
	dbOffsetMin := obtenerOffsetDBMinutos(db)
	rows, err := db.Query(`
		SELECT id, evento_id, monto, metodo_pago, estado, COALESCE(nota, ''),
		       DATE_FORMAT(fecha_pago, '%Y-%m-%d %H:%i:%s')
		FROM evento_anticipos
		WHERE evento_id = ?
		ORDER BY id ASC`, ev.ID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var a EventoAnticipo
			var fechaRaw string
			if rows.Scan(&a.ID, &a.EventoID, &a.Monto, &a.MetodoPago, &a.Estado, &a.Nota, &fechaRaw) == nil {
				a.Fecha = formatearFechaDesdeDB(fechaRaw, dbOffsetMin, loc)
				ev.Anticipos = append(ev.Anticipos, a)
				if a.Estado != "Reembolsado" {
					ev.TotalAnticipos = redondearCentavos(ev.TotalAnticipos + a.Monto)
				}
			}
		}
	}

	cfgMenu := obtenerConfigMenu(db)
	ev.DescuentoEfectivoActivo = cfgMenu.DescuentoEfectivoActivo
	ev.SaldoPendiente, ev.ExcedenteAnticipo, ev.TotalEfectivoSaldo, ev.DescuentoEfectivoSaldo =
		calcularSaldosEvento(ev.SubtotalConsumo, ev.TotalAnticipos, cfgMenu.DescuentoEfectivoActivo)

	if ev.Estado == "Liquidado" {
		if metodoPago.Valid {
			ev.MetodoPago = metodoPago.String
		}
		ev.TotalLiquidado = redondearCentavos(totalOrd)
		efec, tarj, trans := resolverMontosPagoOrdenCompleto(ev.MetodoPago, totalOrd, pagoEfec, pagoTarj, pagoTrans)
		ev.PagoEfectivo = efec
		ev.PagoTarjeta = tarj
		ev.PagoTransferencia = trans
		ev.Propina = redondearCentavos(propina)
	}

	return ev, nil
}

func getEventos(c *gin.Context) {
	filtro := strings.ToLower(strings.TrimSpace(c.DefaultQuery("estado", "activos")))
	whereSQL := ""
	switch filtro {
	case "", "activos":
		whereSQL = " WHERE e.estado IN ('Reservado', 'En curso')"
	case "historial":
		whereSQL = " WHERE e.estado IN ('Liquidado', 'Cancelado')"
	case "todos":
		whereSQL = ""
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Filtro inválido (usa activos, historial o todos)"})
		return
	}

	cfgMenu := obtenerConfigMenu(db)
	rows, err := db.Query(`
		SELECT e.id, e.orden_id, e.titulo, COALESCE(e.telefono, ''),
		       DATE_FORMAT(e.fecha_evento, '%Y-%m-%d %H:%i'),
		       e.personas, COALESCE(e.notas, ''), e.estado, COALESCE(e.es_prueba, 0),
		       COALESCE((SELECT SUM(od.subtotal) FROM orden_detalles od WHERE od.orden_id = e.orden_id), 0),
		       COALESCE((SELECT SUM(od.cantidad) FROM orden_detalles od WHERE od.orden_id = e.orden_id), 0),
		       COALESCE((SELECT SUM(a.monto) FROM evento_anticipos a WHERE a.evento_id = e.id AND a.estado IN ('Activo','Retenido')), 0),
		       COALESCE((SELECT COUNT(*) FROM evento_anticipos a WHERE a.evento_id = e.id AND a.estado IN ('Activo','Retenido')), 0)
		FROM eventos e` + whereSQL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar los eventos"})
		return
	}
	defer rows.Close()

	lista := []EventoResumen{}
	for rows.Next() {
		var ev EventoResumen
		var fechaISO string
		if err := rows.Scan(
			&ev.ID, &ev.OrdenID, &ev.Titulo, &ev.Telefono,
			&fechaISO, &ev.Personas, &ev.Notas, &ev.Estado, &ev.EsPrueba,
			&ev.SubtotalConsumo, &ev.CantidadItems,
			&ev.TotalAnticipos, &ev.AnticiposCount,
		); err != nil {
			continue
		}
		ev.FechaEventoISO = fechaISO
		ev.FechaEvento = formatearFechaEventoDisplay(fechaISO)
		ev.DescuentoEfectivoActivo = cfgMenu.DescuentoEfectivoActivo
		ev.SaldoPendiente, ev.ExcedenteAnticipo, _, _ =
			calcularSaldosEvento(ev.SubtotalConsumo, ev.TotalAnticipos, cfgMenu.DescuentoEfectivoActivo)
		lista = append(lista, ev)
	}

	prioridadEstado := func(est string) int {
		switch est {
		case "En curso":
			return 0
		case "Reservado":
			return 1
		case "Liquidado":
			return 2
		default:
			return 3
		}
	}
	sort.SliceStable(lista, func(i, j int) bool {
		pi, pj := prioridadEstado(lista[i].Estado), prioridadEstado(lista[j].Estado)
		if pi != pj {
			return pi < pj
		}
		if pi <= 1 {
			return lista[i].FechaEventoISO < lista[j].FechaEventoISO
		}
		return lista[i].FechaEventoISO > lista[j].FechaEventoISO
	})

	c.JSON(http.StatusOK, lista)
}

func crearEvento(c *gin.Context) {
	var req CrearEventoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Título y fecha del evento son obligatorios"})
		return
	}

	titulo := strings.TrimSpace(req.Titulo)
	if titulo == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "El título o nombre del evento es obligatorio"})
		return
	}
	fechaEvento, err := parsearFechaEvento(req.FechaEvento)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Personas < 0 {
		req.Personas = 0
	}

	var antMonto float64
	var antMetodo, antNota string
	if req.AnticipoInicio != nil && req.AnticipoInicio.Monto > 0 {
		antMonto = redondearCentavos(req.AnticipoInicio.Monto)
		antMetodo, err = normalizarMetodoAnticipo(req.AnticipoInicio.MetodoPago)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		antNota = normalizarNota(req.AnticipoInicio.Nota)
		if antMetodo == "Tarjeta" && req.AnticipoInicio.CobrarEnTerminal && !req.EsPrueba {
			if err := cobrarEnTerminal(fmt.Sprintf("anticipo-nuevo-%d", time.Now().Unix()), antMonto); err != nil {
				c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
				return
			}
		}
	}

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno de base de datos"})
		return
	}

	resOrd, err := tx.Exec(
		"INSERT INTO ordenes (mesa_id, cliente_nombre, tipo, estado, total, es_prueba) VALUES (NULL, ?, 'Evento', 'Abierta', 0.00, ?)",
		titulo, req.EsPrueba,
	)
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo abrir la orden del evento"})
		return
	}
	ordenID, _ := resOrd.LastInsertId()

	resEv, err := tx.Exec(`
		INSERT INTO eventos (orden_id, titulo, telefono, fecha_evento, personas, notas, estado, es_prueba)
		VALUES (?, ?, ?, ?, ?, ?, 'Reservado', ?)`,
		ordenID, titulo, strings.TrimSpace(req.Telefono), fechaEvento.Format("2006-01-02 15:04:00"),
		req.Personas, strings.TrimSpace(req.Notas), req.EsPrueba,
	)
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo registrar el evento"})
		return
	}
	eventoID, _ := resEv.LastInsertId()

	if antMonto > 0 {
		if _, err := tx.Exec(`
			INSERT INTO evento_anticipos (evento_id, orden_id, monto, metodo_pago, estado, nota, es_prueba)
			VALUES (?, ?, ?, ?, 'Activo', ?, ?)`,
			eventoID, ordenID, antMonto, antMetodo, antNota, req.EsPrueba,
		); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo registrar el anticipo inicial"})
			return
		}
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar la reservación"})
		return
	}

	detalle, err := cargarEventoDetalle(int(eventoID))
	if err != nil {
		c.JSON(http.StatusCreated, gin.H{"id": eventoID, "orden_id": ordenID, "mensaje": "Evento creado"})
		return
	}
	c.JSON(http.StatusCreated, detalle)
}

func getEventoDetalle(c *gin.Context) {
	eventoID, err := strconv.Atoi(c.Param("id"))
	if err != nil || eventoID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de evento inválido"})
		return
	}

	detalle, err := cargarEventoDetalle(eventoID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "El evento no existe"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al cargar el evento"})
		return
	}
	c.JSON(http.StatusOK, detalle)
}

func actualizarEvento(c *gin.Context) {
	eventoID, err := strconv.Atoi(c.Param("id"))
	if err != nil || eventoID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de evento inválido"})
		return
	}

	var req ActualizarEventoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Título y fecha del evento son obligatorios"})
		return
	}

	titulo := strings.TrimSpace(req.Titulo)
	if titulo == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "El título del evento es obligatorio"})
		return
	}
	fechaEvento, err := parsearFechaEvento(req.FechaEvento)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Personas < 0 {
		req.Personas = 0
	}

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	var ordenID int
	var estado string
	err = tx.QueryRow("SELECT orden_id, estado FROM eventos WHERE id = ? FOR UPDATE", eventoID).Scan(&ordenID, &estado)
	if err == sql.ErrNoRows {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"error": "El evento no existe"})
		return
	}
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el evento"})
		return
	}
	if estado != "Reservado" && estado != "En curso" {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "No se puede editar un evento ya liquidado o cancelado"})
		return
	}

	if _, err := tx.Exec(`
		UPDATE eventos
		SET titulo = ?, telefono = ?, fecha_evento = ?, personas = ?, notas = ?
		WHERE id = ?`,
		titulo, strings.TrimSpace(req.Telefono), fechaEvento.Format("2006-01-02 15:04:00"),
		req.Personas, strings.TrimSpace(req.Notas), eventoID,
	); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo actualizar el evento"})
		return
	}

	if _, err := tx.Exec("UPDATE ordenes SET cliente_nombre = ? WHERE id = ?", titulo, ordenID); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo actualizar el nombre de la orden"})
		return
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron guardar los cambios"})
		return
	}

	detalle, err := cargarEventoDetalle(eventoID)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"mensaje": "Evento actualizado"})
		return
	}
	c.JSON(http.StatusOK, detalle)
}

func cambiarEstadoEvento(c *gin.Context) {
	eventoID, err := strconv.Atoi(c.Param("id"))
	if err != nil || eventoID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de evento inválido"})
		return
	}

	var req CambiarEstadoEventoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Debes indicar el estado"})
		return
	}

	var nuevoEstado string
	switch strings.ToLower(strings.TrimSpace(req.Estado)) {
	case "reservado":
		nuevoEstado = "Reservado"
	case "en curso", "en_curso":
		nuevoEstado = "En curso"
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Estado inválido (usa 'Reservado' o 'En curso')"})
		return
	}

	var estadoActual string
	err = db.QueryRow("SELECT estado FROM eventos WHERE id = ?", eventoID).Scan(&estadoActual)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "El evento no existe"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el evento"})
		return
	}
	if estadoActual != "Reservado" && estadoActual != "En curso" {
		c.JSON(http.StatusConflict, gin.H{"error": "El evento ya fue cerrado"})
		return
	}

	if _, err := db.Exec("UPDATE eventos SET estado = ? WHERE id = ?", nuevoEstado, eventoID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo cambiar el estado del evento"})
		return
	}

	detalle, err := cargarEventoDetalle(eventoID)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"estado": nuevoEstado})
		return
	}
	c.JSON(http.StatusOK, detalle)
}

func registrarAnticipoEvento(c *gin.Context) {
	eventoID, err := strconv.Atoi(c.Param("id"))
	if err != nil || eventoID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de evento inválido"})
		return
	}

	var req RegistrarAnticipoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos de anticipo inválidos"})
		return
	}

	monto := redondearCentavos(req.Monto)
	if monto <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "El monto del anticipo debe ser mayor a $0"})
		return
	}
	metodo, err := normalizarMetodoAnticipo(req.MetodoPago)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var ordenID int
	var estado string
	var esPrueba bool
	err = db.QueryRow("SELECT orden_id, estado, COALESCE(es_prueba, 0) FROM eventos WHERE id = ?", eventoID).
		Scan(&ordenID, &estado, &esPrueba)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "El evento no existe"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el evento"})
		return
	}
	if estado != "Reservado" && estado != "En curso" {
		c.JSON(http.StatusConflict, gin.H{"error": "No se pueden registrar anticipos en un evento cerrado"})
		return
	}

	if metodo == "Tarjeta" && req.CobrarEnTerminal && !esPrueba {
		if err := cobrarEnTerminal(fmt.Sprintf("anticipo-ev-%d", eventoID), monto); err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
	}

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	var estadoLock string
	if err := tx.QueryRow("SELECT estado FROM eventos WHERE id = ? FOR UPDATE", eventoID).Scan(&estadoLock); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al bloquear el evento"})
		return
	}
	if estadoLock != "Reservado" && estadoLock != "En curso" {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "El evento ya fue cerrado"})
		return
	}

	res, err := tx.Exec(`
		INSERT INTO evento_anticipos (evento_id, orden_id, monto, metodo_pago, estado, nota, es_prueba)
		VALUES (?, ?, ?, ?, 'Activo', ?, ?)`,
		eventoID, ordenID, monto, metodo, normalizarNota(req.Nota), esPrueba,
	)
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo registrar el anticipo"})
		return
	}
	anticipoID, _ := res.LastInsertId()

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar el anticipo"})
		return
	}

	detalle, err := cargarEventoDetalle(eventoID)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"mensaje": "Anticipo registrado", "anticipo_id": anticipoID})
		return
	}

	var ticketErr string
	if req.Imprimir {
		ticketText := formatearComprobanteEvento(construirTicketEventoData(detalle), time.Now().In(zonaMexico()))
		if err := enviarImpresionPoint(fmt.Sprintf("evento-%d-ant-%d", eventoID, anticipoID), ticketText); err != nil {
			ticketErr = err.Error()
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje":      "Anticipo registrado exitosamente",
		"anticipo_id":  anticipoID,
		"evento":       detalle,
		"ticket_error": ticketErr,
	})
}

func liquidarEvento(c *gin.Context) {
	eventoID, err := strconv.Atoi(c.Param("id"))
	if err != nil || eventoID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de evento inválido"})
		return
	}

	var req LiquidarEventoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		req.MetodoPago = "Efectivo"
		req.Imprimir = true
	}

	var ordenID int
	var estado string
	var esPrueba bool
	err = db.QueryRow("SELECT orden_id, estado, COALESCE(es_prueba, 0) FROM eventos WHERE id = ?", eventoID).
		Scan(&ordenID, &estado, &esPrueba)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "El evento no existe"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el evento"})
		return
	}
	if estado == "Liquidado" {
		c.JSON(http.StatusConflict, gin.H{"error": "Este evento ya fue liquidado"})
		return
	}
	if estado == "Cancelado" {
		c.JSON(http.StatusConflict, gin.H{"error": "No se puede liquidar un evento cancelado"})
		return
	}

	var subtotalConsumo, totalAnticipos float64
	if err := db.QueryRow("SELECT COALESCE(SUM(subtotal), 0) FROM orden_detalles WHERE orden_id = ?", ordenID).Scan(&subtotalConsumo); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al calcular el consumo del evento"})
		return
	}
	if err := db.QueryRow("SELECT COALESCE(SUM(monto), 0) FROM evento_anticipos WHERE evento_id = ? AND estado IN ('Activo','Retenido')", eventoID).Scan(&totalAnticipos); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar los anticipos"})
		return
	}
	if subtotalConsumo <= 0 && totalAnticipos <= 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "Agrega al menos un platillo o anticipo antes de liquidar el evento"})
		return
	}

	cfgMenu := obtenerConfigMenu(db)
	cobro, excedente, err := calcularLiquidacionEvento(
		subtotalConsumo,
		totalAnticipos,
		req.MetodoPago,
		req.Propina,
		req.MontoTarjeta,
		cfgMenu.DescuentoEfectivoActivo,
	)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if cobro.PagoTarjeta > 0 && !esPrueba {
		if err := cobrarEnTerminal(fmt.Sprintf("evento-%d", eventoID), cobro.PagoTarjeta); err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
	}

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	var estadoLock string
	if err := tx.QueryRow("SELECT estado FROM eventos WHERE id = ? FOR UPDATE", eventoID).Scan(&estadoLock); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al verificar el evento"})
		return
	}
	if estadoLock != "Reservado" && estadoLock != "En curso" {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "El evento ya fue cerrado"})
		return
	}
	if status, msg := verificarOrdenAbierta(tx, strconv.Itoa(ordenID)); status != 0 {
		tx.Rollback()
		c.JSON(status, gin.H{"error": msg})
		return
	}

	if _, err := tx.Exec(`
		UPDATE ordenes
		SET estado = 'Pagada', fecha_pago = NOW(), metodo_pago = ?, comision = 0, propina = ?,
		    total = ?, pago_efectivo = ?, pago_tarjeta = ?, pago_transferencia = ?
		WHERE id = ?`,
		cobro.MetodoPago, cobro.Propina, cobro.TotalFinal,
		cobro.PagoEfectivo, cobro.PagoTarjeta, cobro.PagoTransferencia, ordenID,
	); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo cerrar la cuenta del evento"})
		return
	}

	if _, err := tx.Exec("UPDATE eventos SET estado = 'Liquidado' WHERE id = ?", eventoID); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo marcar el evento como liquidado"})
		return
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar la liquidación"})
		return
	}

	detalle, errDet := cargarEventoDetalle(eventoID)
	var ticketErr string
	if req.Imprimir && errDet == nil {
		ticketText := formatearComprobanteEvento(construirTicketEventoData(detalle), time.Now().In(zonaMexico()))
		if err := enviarImpresionPoint(fmt.Sprintf("evento-%d-liq", eventoID), ticketText); err != nil {
			ticketErr = err.Error()
		}
	}

	resp := gin.H{
		"mensaje":            "Evento liquidado exitosamente",
		"metodo_pago":        cobro.MetodoPago,
		"subtotal_consumo":   subtotalConsumo,
		"total_anticipos":    totalAnticipos,
		"excedente_anticipo": excedente,
		"descuento":          cobro.DescuentoEfectivo,
		"propina":            cobro.Propina,
		"pago_efectivo":      cobro.PagoEfectivo,
		"pago_tarjeta":       cobro.PagoTarjeta,
		"pago_transferencia": cobro.PagoTransferencia,
		"total_liquidado":    cobro.TotalFinal,
		"ticket_error":       ticketErr,
	}
	if errDet == nil {
		resp["evento"] = detalle
	}
	c.JSON(http.StatusOK, resp)
}

func cancelarEvento(c *gin.Context) {
	eventoID, err := strconv.Atoi(c.Param("id"))
	if err != nil || eventoID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de evento inválido"})
		return
	}

	var req CancelarEventoRequest
	_ = c.ShouldBindJSON(&req)

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	var ordenID int
	var estado string
	err = tx.QueryRow("SELECT orden_id, estado FROM eventos WHERE id = ? FOR UPDATE", eventoID).Scan(&ordenID, &estado)
	if err == sql.ErrNoRows {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"error": "El evento no existe"})
		return
	}
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el evento"})
		return
	}
	if estado == "Liquidado" {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "No se puede cancelar un evento ya liquidado"})
		return
	}
	if estado == "Cancelado" {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "El evento ya fue cancelado"})
		return
	}

	var anticiposActivos int
	if err := tx.QueryRow("SELECT COUNT(*) FROM evento_anticipos WHERE evento_id = ? AND estado = 'Activo'", eventoID).Scan(&anticiposActivos); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al verificar anticipos"})
		return
	}

	if anticiposActivos > 0 {
		accion := strings.ToLower(strings.TrimSpace(req.AccionAnticipos))
		var nuevoEstadoAnt string
		switch accion {
		case "retener":
			nuevoEstadoAnt = "Retenido"
		case "reembolsar":
			nuevoEstadoAnt = "Reembolsado"
		default:
			tx.Rollback()
			c.JSON(http.StatusBadRequest, gin.H{"error": "Indica si el anticipo se retiene o se reembolsa ('retener' o 'reembolsar')"})
			return
		}
		if _, err := tx.Exec("UPDATE evento_anticipos SET estado = ? WHERE evento_id = ? AND estado = 'Activo'", nuevoEstadoAnt, eventoID); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo actualizar el estado de los anticipos"})
			return
		}
	}

	if _, err := tx.Exec("UPDATE eventos SET estado = 'Cancelado' WHERE id = ?", eventoID); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo cancelar el evento"})
		return
	}
	if _, err := tx.Exec("UPDATE ordenes SET estado = 'Cancelada' WHERE id = ?", ordenID); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo cancelar la orden del evento"})
		return
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar la cancelación"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje":   "Evento cancelado exitosamente",
		"evento_id": eventoID,
	})
}

func imprimirEvento(c *gin.Context) {
	eventoID, err := strconv.Atoi(c.Param("id"))
	if err != nil || eventoID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de evento inválido"})
		return
	}

	detalle, err := cargarEventoDetalle(eventoID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "El evento no existe"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al cargar el evento"})
		return
	}

	ticketText := formatearComprobanteEvento(construirTicketEventoData(detalle), time.Now().In(zonaMexico()))
	if err := enviarImpresionPoint(fmt.Sprintf("evento-%d", eventoID), ticketText); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje":   "Comprobante del evento enviado a la terminal",
		"evento_id": eventoID,
	})
}
