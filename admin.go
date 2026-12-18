package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"fmt"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	duracionTokenAdmin     = 24 * time.Hour
	tasaComisionTerminalMP = 0.0406 // 3.5% + 16% IVA Mercado Pago Point Smart
)

func redondearCentavos(v float64) float64 {
	return math.Round(v*100) / 100
}

type AdminLoginRequest struct {
	Usuario  string `json:"usuario" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type AdminProductoRequest struct {
	Nombre    string  `json:"nombre" binding:"required"`
	Precio    float64 `json:"precio" binding:"required"`
	Categoria string  `json:"categoria" binding:"required"`
	Activo    *bool   `json:"activo"`
}

type AdminEstadoProductoRequest struct {
	Activo *bool `json:"activo" binding:"required"`
}

type ReiniciarHistorialRequest struct {
	Password        string `json:"password" binding:"required"`
	IncluirAbiertas bool   `json:"incluir_abiertas"`
}

type ResumenMetodoPago struct {
	Cantidad int     `json:"cantidad"`
	Total    float64 `json:"total"`
}

type TopProductoReporte struct {
	ProductoID int     `json:"producto_id"`
	Nombre     string  `json:"nombre"`
	Categoria  string  `json:"categoria"`
	Cantidad   int     `json:"cantidad"`
	Total      float64 `json:"total"`
}

type OrdenHistorico struct {
	ID                 int     `json:"id"`
	Tipo               string  `json:"tipo"`
	NumeroMesa         int     `json:"numero_mesa"`
	ClienteNombre      string  `json:"cliente_nombre"`
	Estado             string  `json:"estado"`
	MetodoPago         string  `json:"metodo_pago"`
	Total              float64 `json:"total"`
	Comision           float64 `json:"comision"`
	Propina            float64 `json:"propina"`
	PagoEfectivo       float64 `json:"pago_efectivo"`
	PagoTarjeta        float64 `json:"pago_tarjeta"`
	PagoTransferencia  float64 `json:"pago_transferencia"`
	AnticiposAplicados float64 `json:"anticipos_aplicados"`
	SubtotalMenu       float64 `json:"subtotal_menu"`
	DescuentoEfectivo  float64 `json:"descuento_efectivo"`
	ComisionTerminal   float64 `json:"comision_terminal"`
	IngresoNeto        float64 `json:"ingreso_neto"`
	Fecha              string  `json:"fecha"`
	CantidadItems      int     `json:"cantidad_items"`
}

type ReporteVentasResponse struct {
	Periodo                string                 `json:"periodo"`
	Etiqueta               string                 `json:"etiqueta"`
	Desde                  string                 `json:"desde"`
	Hasta                  string                 `json:"hasta"`
	TotalVendido           float64                `json:"total_vendido"`
	TotalConsumoBase       float64                `json:"total_consumo_base"`
	TotalPropinas          float64                `json:"total_propinas"`
	TotalAjusteTarjeta     float64                `json:"total_ajuste_tarjeta"`
	TotalMenuBruto         float64                `json:"total_menu_bruto"`
	TotalDescuentoEfectivo float64                `json:"total_descuento_efectivo"`
	TotalComisionTerminal  float64                `json:"total_comision_terminal"`
	TarjetaNeto            float64                `json:"tarjeta_neto"`
	IngresoNetoTotal       float64                `json:"ingreso_neto_total"`
	IngresoNetoNegocio     float64                `json:"ingreso_neto_negocio"`
	OrdenesPagadas         int                    `json:"ordenes_pagadas"`
	OrdenesCanceladas      int                    `json:"ordenes_canceladas"`
	OrdenesPrueba          int                    `json:"ordenes_prueba"`
	TicketPromedio         float64                `json:"ticket_promedio"`
	Efectivo               ResumenMetodoPago      `json:"efectivo"`
	Tarjeta                ResumenMetodoPago      `json:"tarjeta"`
	Transferencia          ResumenMetodoPago      `json:"transferencia"`
	Comedor                ResumenMetodoPago      `json:"comedor"`
	ParaLlevar             ResumenMetodoPago      `json:"para_llevar"`
	Eventos                ResumenMetodoPago      `json:"eventos"`
	Anticipos              ResumenMetodoPago      `json:"anticipos"`
	TopProductos           []TopProductoReporte   `json:"top_productos"`
	Ordenes                []OrdenHistorico       `json:"ordenes"`
	AnticiposLista         []AnticipoResumenTurno `json:"anticipos_lista"`
}

func credencialesAdmin() (string, string) {
	user := strings.TrimSpace(os.Getenv("ADMIN_USER"))
	if user == "" {
		user = "admin"
	}
	pass := os.Getenv("ADMIN_PASS")
	if pass == "" {
		pass = "rinconcito2026"
	}
	return user, pass
}

func secretoAdmin() []byte {
	if s := os.Getenv("ADMIN_TOKEN_SECRET"); s != "" {
		return []byte(s)
	}
	user, pass := credencialesAdmin()
	sum := sha256.Sum256([]byte(user + ":" + pass + ":rinconcito-admin-v1"))
	return sum[:]
}

func firmarPayloadAdmin(payload string) string {
	mac := hmac.New(sha256.New, secretoAdmin())
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func generarTokenAdmin(usuario string, ahora time.Time) string {
	exp := ahora.Add(duracionTokenAdmin).Unix()
	payloadRaw := fmt.Sprintf("%s|%d", usuario, exp)
	payloadEnc := base64.RawURLEncoding.EncodeToString([]byte(payloadRaw))
	return payloadEnc + "." + firmarPayloadAdmin(payloadEnc)
}

func validarTokenAdmin(token string, ahora time.Time) (string, bool) {
	partes := strings.Split(strings.TrimSpace(token), ".")
	if len(partes) != 2 {
		return "", false
	}
	firmaEsperada := firmarPayloadAdmin(partes[0])
	if subtle.ConstantTimeCompare([]byte(partes[1]), []byte(firmaEsperada)) != 1 {
		return "", false
	}

	raw, err := base64.RawURLEncoding.DecodeString(partes[0])
	if err != nil {
		return "", false
	}
	usuario, expStr, ok := strings.Cut(string(raw), "|")
	if !ok || usuario == "" {
		return "", false
	}
	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || ahora.Unix() > expUnix {
		return "", false
	}
	return usuario, true
}

func adminLogin(c *gin.Context) {
	var req AdminLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Ingresa usuario y contraseña"})
		return
	}

	userEsperado, passEsperada := credencialesAdmin()
	userOK := subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.Usuario)), []byte(userEsperado)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(req.Password), []byte(passEsperada)) == 1
	if !userOK || !passOK {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Usuario o contraseña incorrectos"})
		return
	}

	token := generarTokenAdmin(userEsperado, time.Now())
	c.JSON(http.StatusOK, gin.H{
		"token":     token,
		"usuario":   userEsperado,
		"expira_en": int(duracionTokenAdmin.Seconds()),
	})
}

func requerirAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		auth := strings.TrimSpace(c.GetHeader("Authorization"))
		token := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer"))
		if !strings.HasPrefix(auth, "Bearer ") || token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Sesión de administrador inválida o expirada"})
			return
		}
		usuario, ok := validarTokenAdmin(token, time.Now())
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Sesión de administrador inválida o expirada"})
			return
		}
		c.Set("admin_usuario", usuario)
		c.Next()
	}
}

func zonaMexico() *time.Location {
	loc, err := time.LoadLocation("America/Mexico_City")
	if err != nil {
		return time.FixedZone("CST", -6*3600)
	}
	return loc
}

func obtenerOffsetDBMinutos(database *sql.DB) int {
	var min int
	if err := database.QueryRow("SELECT TIMESTAMPDIFF(MINUTE, UTC_TIMESTAMP(), NOW())").Scan(&min); err != nil {
		return 0
	}
	return min
}

func calcularVentanaReporte(periodo, desdeStr, hastaStr string, ahora time.Time, loc *time.Location) (inicioUTC, finUTC time.Time, usarFiltro bool, etiqueta, desdeOut, hastaOut string, err error) {
	if loc == nil {
		loc = time.UTC
	}
	ahoraLoc := ahora.In(loc)
	hoy := time.Date(ahoraLoc.Year(), ahoraLoc.Month(), ahoraLoc.Day(), 0, 0, 0, 0, loc)
	p := strings.ToLower(strings.TrimSpace(periodo))
	if p == "" {
		p = "dia"
	}

	switch p {
	case "dia":
		dia := hoy
		if strings.TrimSpace(desdeStr) != "" {
			parsed, parseErr := time.ParseInLocation("2006-01-02", strings.TrimSpace(desdeStr), loc)
			if parseErr != nil {
				return time.Time{}, time.Time{}, false, "", "", "", fmt.Errorf("fecha inválida (usa YYYY-MM-DD)")
			}
			dia = parsed
		}
		fin := dia.AddDate(0, 0, 1)
		return dia.UTC(), fin.UTC(), true, "Día " + dia.Format("02/01/2006"), dia.Format("2006-01-02"), dia.Format("2006-01-02"), nil

	case "semana":
		inicio := hoy.AddDate(0, 0, -6)
		fin := hoy.AddDate(0, 0, 1)
		etq := fmt.Sprintf("Últimos 7 días (%s - %s)", inicio.Format("02/01"), hoy.Format("02/01"))
		return inicio.UTC(), fin.UTC(), true, etq, inicio.Format("2006-01-02"), hoy.Format("2006-01-02"), nil

	case "mes":
		inicio := time.Date(hoy.Year(), hoy.Month(), 1, 0, 0, 0, 0, loc)
		fin := inicio.AddDate(0, 1, 0)
		etq := fmt.Sprintf("Mes %s", inicio.Format("01/2006"))
		return inicio.UTC(), fin.UTC(), true, etq, inicio.Format("2006-01-02"), fin.AddDate(0, 0, -1).Format("2006-01-02"), nil

	case "todo":
		return time.Time{}, time.Time{}, false, "Histórico completo", "", "", nil

	case "rango":
		dStr := strings.TrimSpace(desdeStr)
		if dStr == "" {
			return time.Time{}, time.Time{}, false, "", "", "", fmt.Errorf("debes indicar la fecha inicial")
		}
		desde, parseErr := time.ParseInLocation("2006-01-02", dStr, loc)
		if parseErr != nil {
			return time.Time{}, time.Time{}, false, "", "", "", fmt.Errorf("fecha inicial inválida (usa YYYY-MM-DD)")
		}
		hStr := strings.TrimSpace(hastaStr)
		if hStr == "" {
			hStr = dStr
		}
		hasta, parseErr := time.ParseInLocation("2006-01-02", hStr, loc)
		if parseErr != nil {
			return time.Time{}, time.Time{}, false, "", "", "", fmt.Errorf("fecha final inválida (usa YYYY-MM-DD)")
		}
		if hasta.Before(desde) {
			return time.Time{}, time.Time{}, false, "", "", "", fmt.Errorf("la fecha final no puede ser menor a la inicial")
		}
		fin := hasta.AddDate(0, 0, 1)
		etq := fmt.Sprintf("Del %s al %s", desde.Format("02/01/2006"), hasta.Format("02/01/2006"))
		return desde.UTC(), fin.UTC(), true, etq, desde.Format("2006-01-02"), hasta.Format("2006-01-02"), nil

	default:
		return time.Time{}, time.Time{}, false, "", "", "", fmt.Errorf("periodo no válido (usa dia, semana, mes, rango o todo)")
	}
}

func formatearFechaDesdeDB(rawFecha string, dbOffsetMin int, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	dbLoc := time.FixedZone("DB", dbOffsetMin*60)
	t, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(rawFecha), dbLoc)
	if err != nil {
		return rawFecha
	}
	return t.In(loc).Format("02/01/2006 15:04")
}

func acumularOrdenEnReporte(rep *ReporteVentasResponse, ord *OrdenHistorico) {
	if ord.Estado == "Pagada" {
		subtotalMenu := ord.SubtotalMenu
		if subtotalMenu > 0 && ord.AnticiposAplicados > 0 {
			subtotalMenu = math.Max(0, subtotalMenu-ord.AnticiposAplicados)
		} else if subtotalMenu <= 0 {
			subtotalMenu = math.Max(0, ord.Total-ord.Propina-ord.Comision)
		}
		ord.SubtotalMenu = redondearCentavos(subtotalMenu)

		rep.OrdenesPagadas++
		rep.TotalVendido = redondearCentavos(rep.TotalVendido + ord.Total)
		rep.TotalMenuBruto = redondearCentavos(rep.TotalMenuBruto + ord.SubtotalMenu)
		rep.TotalPropinas = redondearCentavos(rep.TotalPropinas + ord.Propina)
		rep.TotalAjusteTarjeta = redondearCentavos(rep.TotalAjusteTarjeta + ord.Comision)

		efec, tarj, trans := resolverMontosPagoOrdenCompleto(ord.MetodoPago, ord.Total, ord.PagoEfectivo, ord.PagoTarjeta, ord.PagoTransferencia)
		ord.PagoEfectivo = efec
		ord.PagoTarjeta = tarj
		ord.PagoTransferencia = trans
		ord.ComisionTerminal = 0

		if tarj > 0 {
			ord.ComisionTerminal = redondearCentavos(tarj * tasaComisionTerminalMP)
			tarjetaNetaOrd := redondearCentavos(tarj - ord.ComisionTerminal)

			rep.Tarjeta.Cantidad++
			rep.Tarjeta.Total = redondearCentavos(rep.Tarjeta.Total + tarj)
			rep.TotalComisionTerminal = redondearCentavos(rep.TotalComisionTerminal + ord.ComisionTerminal)
			rep.TarjetaNeto = redondearCentavos(rep.TarjetaNeto + tarjetaNetaOrd)
		}

		if efec > 0 {
			rep.Efectivo.Cantidad++
			rep.Efectivo.Total = redondearCentavos(rep.Efectivo.Total + efec)
		}

		if trans > 0 {
			rep.Transferencia.Cantidad++
			rep.Transferencia.Total = redondearCentavos(rep.Transferencia.Total + trans)
		}

		desc := 0.0
		if efec > 0 {
			desc = redondearCentavos(ord.SubtotalMenu + ord.Propina + ord.Comision - ord.Total)
			if desc < 0 {
				desc = 0
			}
		}
		ord.DescuentoEfectivo = desc
		rep.TotalDescuentoEfectivo = redondearCentavos(rep.TotalDescuentoEfectivo + desc)
		ord.IngresoNeto = redondearCentavos(ord.Total - ord.ComisionTerminal)

		switch {
		case strings.EqualFold(ord.Tipo, "Para Llevar"):
			rep.ParaLlevar.Cantidad++
			rep.ParaLlevar.Total = redondearCentavos(rep.ParaLlevar.Total + ord.Total)
		case strings.EqualFold(ord.Tipo, "Evento"):
			rep.Eventos.Cantidad++
			rep.Eventos.Total = redondearCentavos(rep.Eventos.Total + ord.Total)
		default:
			rep.Comedor.Cantidad++
			rep.Comedor.Total = redondearCentavos(rep.Comedor.Total + ord.Total)
		}
	} else if ord.Estado == "Cancelada" {
		rep.OrdenesCanceladas++
	}
}

func acumularAnticipoEnReporte(rep *ReporteVentasResponse, ant AnticipoResumenTurno) {
	if ant.Monto <= 0 {
		return
	}
	monto := redondearCentavos(ant.Monto)
	rep.Anticipos.Cantidad++
	rep.Anticipos.Total = redondearCentavos(rep.Anticipos.Total + monto)
	rep.TotalVendido = redondearCentavos(rep.TotalVendido + monto)
	rep.TotalMenuBruto = redondearCentavos(rep.TotalMenuBruto + monto)
	rep.Eventos.Total = redondearCentavos(rep.Eventos.Total + monto)

	switch strings.ToLower(strings.TrimSpace(ant.MetodoPago)) {
	case "tarjeta":
		comision := redondearCentavos(monto * tasaComisionTerminalMP)
		tarjetaNeta := redondearCentavos(monto - comision)
		rep.Tarjeta.Cantidad++
		rep.Tarjeta.Total = redondearCentavos(rep.Tarjeta.Total + monto)
		rep.TotalComisionTerminal = redondearCentavos(rep.TotalComisionTerminal + comision)
		rep.TarjetaNeto = redondearCentavos(rep.TarjetaNeto + tarjetaNeta)
	case "transferencia":
		rep.Transferencia.Cantidad++
		rep.Transferencia.Total = redondearCentavos(rep.Transferencia.Total + monto)
	default:
		rep.Efectivo.Cantidad++
		rep.Efectivo.Total = redondearCentavos(rep.Efectivo.Total + monto)
	}
}

func finalizarCalculosReporte(rep *ReporteVentasResponse) {
	rep.IngresoNetoTotal = redondearCentavos(rep.Efectivo.Total + rep.TarjetaNeto + rep.Transferencia.Total)
	rep.IngresoNetoNegocio = redondearCentavos(rep.IngresoNetoTotal - rep.TotalPropinas)
	if rep.IngresoNetoNegocio < 0 {
		rep.IngresoNetoNegocio = 0
	}
	rep.TotalConsumoBase = redondearCentavos(rep.TotalVendido - rep.TotalPropinas - rep.TotalAjusteTarjeta)
	if rep.TotalConsumoBase < 0 {
		rep.TotalConsumoBase = 0
	}
	if rep.OrdenesPagadas > 0 {
		rep.TicketPromedio = redondearCentavos(rep.TotalVendido / float64(rep.OrdenesPagadas))
	}
}

func adminGetReporte(c *gin.Context) {
	loc := zonaMexico()
	periodo := strings.ToLower(strings.TrimSpace(c.DefaultQuery("periodo", "dia")))
	inicioUTC, finUTC, usarFiltro, etiqueta, desdeOut, hastaOut, err := calcularVentanaReporte(
		periodo,
		c.Query("desde"),
		c.Query("hasta"),
		time.Now(),
		loc,
	)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	dbOffsetMin := obtenerOffsetDBMinutos(db)
	filtroSQL := ""
	filtroTopSQL := ""
	filtroAntSQL := ""
	var args []interface{}
	if usarFiltro {
		inicioDB := inicioUTC.Add(time.Duration(dbOffsetMin) * time.Minute).Format("2006-01-02 15:04:05")
		finDB := finUTC.Add(time.Duration(dbOffsetMin) * time.Minute).Format("2006-01-02 15:04:05")
		filtroSQL = " AND COALESCE(o.fecha_pago, o.fecha_creacion) >= ? AND COALESCE(o.fecha_pago, o.fecha_creacion) < ?"
		filtroTopSQL = filtroSQL
		filtroAntSQL = " AND a.fecha_pago >= ? AND a.fecha_pago < ?"
		args = append(args, inicioDB, finDB)
	}

	rep := ReporteVentasResponse{
		Periodo:        periodo,
		Etiqueta:       etiqueta,
		Desde:          desdeOut,
		Hasta:          hastaOut,
		TopProductos:   []TopProductoReporte{},
		Ordenes:        []OrdenHistorico{},
		AnticiposLista: []AnticipoResumenTurno{},
	}

	queryOrdenes := `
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
		WHERE o.estado IN ('Pagada', 'Cancelada')
		  AND COALESCE(o.es_prueba, 0) = 0` + filtroSQL + `
		GROUP BY o.id, o.tipo, m.numero_mesa, o.cliente_nombre, o.estado, o.metodo_pago,
		         o.total, o.comision, o.propina, o.pago_efectivo, o.pago_tarjeta, o.pago_transferencia,
		         o.fecha_pago, o.fecha_creacion
		ORDER BY o.id DESC`

	rows, err := db.Query(queryOrdenes, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el histórico de órdenes"})
		return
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
			&fechaRaw, &ord.CantidadItems, &ord.SubtotalMenu, &ord.AnticiposAplicados,
		); err != nil {
			continue
		}
		ord.Fecha = formatearFechaDesdeDB(fechaRaw, dbOffsetMin, loc)

		acumularOrdenEnReporte(&rep, &ord)

		if len(rep.Ordenes) < 200 {
			rep.Ordenes = append(rep.Ordenes, ord)
		}
	}

	queryAnt := `
		SELECT a.id, a.evento_id, e.titulo, a.monto, a.metodo_pago, a.estado, COALESCE(a.nota, ''),
		       DATE_FORMAT(a.fecha_pago, '%Y-%m-%d %H:%i:%s')
		FROM evento_anticipos a
		JOIN eventos e ON a.evento_id = e.id
		WHERE a.estado IN ('Activo', 'Retenido')
		  AND COALESCE(a.es_prueba, 0) = 0` + filtroAntSQL + `
		ORDER BY a.id DESC`
	if antRows, errAnt := db.Query(queryAnt, args...); errAnt == nil {
		defer antRows.Close()
		for antRows.Next() {
			var ant AnticipoResumenTurno
			var fechaRaw string
			if antRows.Scan(&ant.ID, &ant.EventoID, &ant.EventoTitulo, &ant.Monto, &ant.MetodoPago, &ant.Estado, &ant.Nota, &fechaRaw) != nil {
				continue
			}
			ant.Fecha = formatearFechaDesdeDB(fechaRaw, dbOffsetMin, loc)
			acumularAnticipoEnReporte(&rep, ant)
			if len(rep.AnticiposLista) < 200 {
				rep.AnticiposLista = append(rep.AnticiposLista, ant)
			}
		}
	}

	finalizarCalculosReporte(&rep)

	queryTop := `
		SELECT p.id, p.nombre, COALESCE(p.categoria, ''),
		       SUM(od.cantidad), SUM(od.subtotal)
		FROM orden_detalles od
		JOIN ordenes o ON od.orden_id = o.id
		JOIN productos p ON od.producto_id = p.id
		WHERE o.estado = 'Pagada'
		  AND COALESCE(o.es_prueba, 0) = 0` + filtroTopSQL + `
		GROUP BY p.id, p.nombre, p.categoria
		ORDER BY SUM(od.cantidad) DESC, SUM(od.subtotal) DESC
		LIMIT 15`

	topRows, err := db.Query(queryTop, args...)
	if err == nil {
		defer topRows.Close()
		for topRows.Next() {
			var tp TopProductoReporte
			if topRows.Scan(&tp.ProductoID, &tp.Nombre, &tp.Categoria, &tp.Cantidad, &tp.Total) == nil {
				rep.TopProductos = append(rep.TopProductos, tp)
			}
		}
	}

	db.QueryRow("SELECT COUNT(*) FROM ordenes WHERE COALESCE(es_prueba, 0) = 1").Scan(&rep.OrdenesPrueba)

	c.JSON(http.StatusOK, rep)
}

func adminGetProductos(c *gin.Context) {
	rows, err := db.Query("SELECT id, nombre, precio, COALESCE(categoria, ''), activo FROM productos")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el catálogo"})
		return
	}
	defer rows.Close()

	productos := []Producto{}
	for rows.Next() {
		var p Producto
		if err := rows.Scan(&p.ID, &p.Nombre, &p.Precio, &p.Categoria, &p.Activo); err == nil {
			productos = append(productos, p)
		}
	}

	sort.SliceStable(productos, func(i, j int) bool {
		if normalizarCategoria(productos[i].Categoria) != normalizarCategoria(productos[j].Categoria) {
			return compararCategorias(productos[i].Categoria, productos[j].Categoria)
		}
		return strings.ToLower(productos[i].Nombre) < strings.ToLower(productos[j].Nombre)
	})

	c.JSON(http.StatusOK, productos)
}

func adminCrearProducto(c *gin.Context) {
	var req AdminProductoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Faltan datos del platillo"})
		return
	}

	nombre := strings.TrimSpace(req.Nombre)
	categoria := strings.TrimSpace(req.Categoria)
	if nombre == "" || categoria == "" || req.Precio <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Nombre, categoría y precio mayor a cero son obligatorios"})
		return
	}

	activo := true
	if req.Activo != nil {
		activo = *req.Activo
	}

	res, err := db.Exec("INSERT INTO productos (nombre, precio, categoria, activo) VALUES (?, ?, ?, ?)",
		nombre, req.Precio, categoria, activo)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar el platillo"})
		return
	}

	id, _ := res.LastInsertId()
	c.JSON(http.StatusCreated, Producto{
		ID:        int(id),
		Nombre:    nombre,
		Precio:    req.Precio,
		Categoria: categoria,
		Activo:    activo,
	})
}

func adminActualizarProducto(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de producto inválido"})
		return
	}

	var req AdminProductoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Faltan datos del platillo"})
		return
	}

	nombre := strings.TrimSpace(req.Nombre)
	categoria := strings.TrimSpace(req.Categoria)
	if nombre == "" || categoria == "" || req.Precio <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Nombre, categoría y precio mayor a cero son obligatorios"})
		return
	}

	var activoActual bool
	if err := db.QueryRow("SELECT activo FROM productos WHERE id = ?", id).Scan(&activoActual); err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "El producto no existe"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el producto"})
		return
	}

	activo := activoActual
	if req.Activo != nil {
		activo = *req.Activo
	}

	if _, err := db.Exec("UPDATE productos SET nombre = ?, precio = ?, categoria = ?, activo = ? WHERE id = ?",
		nombre, req.Precio, categoria, activo, id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo actualizar el platillo"})
		return
	}

	c.JSON(http.StatusOK, Producto{
		ID:        id,
		Nombre:    nombre,
		Precio:    req.Precio,
		Categoria: categoria,
		Activo:    activo,
	})
}

func adminCambiarEstadoProducto(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de producto inválido"})
		return
	}

	var req AdminEstadoProductoRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Activo == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Debes indicar el estado activo"})
		return
	}

	var existe int
	if err := db.QueryRow("SELECT COUNT(*) FROM productos WHERE id = ?", id).Scan(&existe); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el producto"})
		return
	}
	if existe == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "El producto no existe"})
		return
	}

	if _, err := db.Exec("UPDATE productos SET activo = ? WHERE id = ?", *req.Activo, id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo actualizar el estado del platillo"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":      id,
		"activo":  *req.Activo,
		"mensaje": "Estado actualizado",
	})
}

func liberarMesasSinOrdenesAbiertas(tx *sql.Tx) error {
	_, err := tx.Exec(`
		UPDATE mesas m
		SET m.estado = 'Libre'
		WHERE m.estado = 'Ocupada'
		  AND NOT EXISTS (
			SELECT 1 FROM ordenes o
			WHERE o.mesa_id = m.id AND o.estado NOT IN ('Pagada', 'Cancelada')
		  )`)
	return err
}

func adminLimpiarPruebas(c *gin.Context) {
	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	if _, err := tx.Exec(`
		DELETE FROM evento_anticipos
		WHERE COALESCE(es_prueba, 0) = 1
		   OR orden_id IN (SELECT id FROM ordenes WHERE COALESCE(es_prueba, 0) = 1)`); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron eliminar los anticipos de prueba"})
		return
	}

	if _, err := tx.Exec(`
		DELETE FROM eventos
		WHERE COALESCE(es_prueba, 0) = 1
		   OR orden_id IN (SELECT id FROM ordenes WHERE COALESCE(es_prueba, 0) = 1)`); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron eliminar los eventos de prueba"})
		return
	}

	if _, err := tx.Exec("DELETE FROM orden_detalles WHERE orden_id IN (SELECT id FROM ordenes WHERE COALESCE(es_prueba, 0) = 1)"); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron eliminar los detalles de prueba"})
		return
	}

	res, err := tx.Exec("DELETE FROM ordenes WHERE COALESCE(es_prueba, 0) = 1")
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron eliminar las órdenes de prueba"})
		return
	}
	eliminadas, _ := res.RowsAffected()

	if err := liberarMesasSinOrdenesAbiertas(tx); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron liberar las mesas"})
		return
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar la limpieza"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje":    "Órdenes de prueba eliminadas",
		"eliminadas": eliminadas,
	})
}

func adminReiniciarHistorial(c *gin.Context) {
	var req ReiniciarHistorialRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Debes ingresar la contraseña de administrador"})
		return
	}

	_, passEsperada := credencialesAdmin()
	if subtle.ConstantTimeCompare([]byte(req.Password), []byte(passEsperada)) != 1 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Contraseña de administrador incorrecta"})
		return
	}

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	var eliminadas int64
	if req.IncluirAbiertas {
		if _, err := tx.Exec("DELETE FROM evento_anticipos"); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron eliminar los anticipos"})
			return
		}
		if _, err := tx.Exec("DELETE FROM eventos"); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron eliminar los eventos"})
			return
		}
		if _, err := tx.Exec("DELETE FROM orden_detalles"); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron eliminar los detalles"})
			return
		}
		res, err := tx.Exec("DELETE FROM ordenes")
		if err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron eliminar las órdenes"})
			return
		}
		eliminadas, _ = res.RowsAffected()

		if _, err := tx.Exec("UPDATE mesas SET estado = 'Libre'"); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron liberar las mesas"})
			return
		}
		if _, err := tx.Exec("DELETE FROM cortes_dia"); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron limpiar los cortes"})
			return
		}
	} else {
		if _, err := tx.Exec(`
			DELETE FROM evento_anticipos
			WHERE orden_id IN (SELECT id FROM ordenes WHERE estado IN ('Pagada', 'Cancelada') OR COALESCE(es_prueba, 0) = 1)`); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron eliminar los anticipos del histórico"})
			return
		}
		if _, err := tx.Exec(`
			DELETE FROM eventos
			WHERE estado IN ('Liquidado', 'Cancelado')
			   OR COALESCE(es_prueba, 0) = 1
			   OR orden_id IN (SELECT id FROM ordenes WHERE estado IN ('Pagada', 'Cancelada') OR COALESCE(es_prueba, 0) = 1)`); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron eliminar los eventos del histórico"})
			return
		}
		if _, err := tx.Exec("DELETE FROM orden_detalles WHERE orden_id IN (SELECT id FROM ordenes WHERE estado IN ('Pagada', 'Cancelada') OR COALESCE(es_prueba, 0) = 1)"); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron eliminar los detalles del histórico"})
			return
		}
		res, err := tx.Exec("DELETE FROM ordenes WHERE estado IN ('Pagada', 'Cancelada') OR COALESCE(es_prueba, 0) = 1")
		if err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo reiniciar el histórico"})
			return
		}
		eliminadas, _ = res.RowsAffected()

		if err := liberarMesasSinOrdenesAbiertas(tx); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron liberar las mesas"})
			return
		}
		if _, err := tx.Exec("DELETE FROM cortes_dia"); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron limpiar los cortes"})
			return
		}
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar el reinicio"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje":    "Histórico reiniciado en $0.00",
		"eliminadas": eliminadas,
	})
}
