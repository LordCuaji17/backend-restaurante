package main

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestTokenAdmin(t *testing.T) {
	t.Setenv("ADMIN_USER", "admin")
	t.Setenv("ADMIN_PASS", "clavePrueba123")
	t.Setenv("ADMIN_TOKEN_SECRET", "secreto-test")

	ahora := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	token := generarTokenAdmin("admin", ahora)

	usuario, ok := validarTokenAdmin(token, ahora.Add(2*time.Hour))
	if !ok || usuario != "admin" {
		t.Fatalf("token válido rechazado: ok=%v usuario=%q", ok, usuario)
	}

	// Firma alterada
	alterado := token[:len(token)-1] + "X"
	if alteradaUsuario, okAlterado := validarTokenAdmin(alterado, ahora); okAlterado {
		t.Fatalf("token alterado no debía validarse (usuario=%q)", alteradaUsuario)
	}

	// Token expirado (>24h)
	if _, okExp := validarTokenAdmin(token, ahora.Add(duracionTokenAdmin+time.Second)); okExp {
		t.Fatalf("token expirado no debía validarse")
	}
}

func TestCalcularVentanaReporte(t *testing.T) {
	loc := time.FixedZone("CST", -6*3600)
	ahora := time.Date(2026, 12, 14, 14, 30, 0, 0, loc)

	// Día actual
	ini, fin, usarFiltro, etq, d, h, err := calcularVentanaReporte("dia", "", "", ahora, loc)
	if err != nil || !usarFiltro {
		t.Fatalf("error inesperado en dia: %v", err)
	}
	if d != "2026-12-14" || h != "2026-12-14" || !strings.Contains(etq, "14/12/2026") {
		t.Fatalf("etiqueta/fechas de dia inesperadas: %s (%s - %s)", etq, d, h)
	}
	if fin.Sub(ini) != 24*time.Hour {
		t.Fatalf("duración de dia esperada 24h, fue %v", fin.Sub(ini))
	}

	// Semana (últimos 7 días)
	ini, fin, usarFiltro, _, d, h, err = calcularVentanaReporte("semana", "", "", ahora, loc)
	if err != nil || !usarFiltro {
		t.Fatalf("error inesperado en semana: %v", err)
	}
	if d != "2026-12-08" || h != "2026-12-14" || fin.Sub(ini) != 7*24*time.Hour {
		t.Fatalf("ventana semanal inesperada: %s - %s (%v)", d, h, fin.Sub(ini))
	}

	// Mes actual
	ini, fin, usarFiltro, _, d, h, err = calcularVentanaReporte("mes", "", "", ahora, loc)
	if err != nil || !usarFiltro {
		t.Fatalf("error inesperado en mes: %v", err)
	}
	if d != "2026-12-01" || h != "2026-12-31" || fin.Sub(ini) != 31*24*time.Hour {
		t.Fatalf("ventana mensual inesperada: %s - %s (%v)", d, h, fin.Sub(ini))
	}

	// Todo
	_, _, usarFiltro, etq, _, _, err = calcularVentanaReporte("todo", "", "", ahora, loc)
	if err != nil || usarFiltro || etq != "Histórico completo" {
		t.Fatalf("ventana todo inesperada: usarFiltro=%v etq=%q err=%v", usarFiltro, etq, err)
	}

	// Rango válido
	ini, fin, usarFiltro, _, d, h, err = calcularVentanaReporte("rango", "2026-12-01", "2026-12-05", ahora, loc)
	if err != nil || !usarFiltro || d != "2026-12-01" || h != "2026-12-05" || fin.Sub(ini) != 5*24*time.Hour {
		t.Fatalf("rango válido inesperado: %s - %s (%v) err=%v", d, h, fin.Sub(ini), err)
	}

	// Rango inválido (hasta < desde)
	if _, _, _, _, _, _, err = calcularVentanaReporte("rango", "2026-12-10", "2026-12-05", ahora, loc); err == nil {
		t.Fatalf("se esperaba error cuando hasta < desde")
	}
}

func TestFormatearFechaDesdeDB(t *testing.T) {
	loc := time.FixedZone("CST", -6*3600)

	// DB en UTC (offset 0): 20:30 UTC -> 14:30 CST
	resUTC := formatearFechaDesdeDB("2026-12-14 20:30:00", 0, loc)
	if resUTC != "14/12/2026 14:30" {
		t.Fatalf("conversión desde UTC incorrecta: %q", resUTC)
	}

	// DB en CST (offset -360): 14:30 CST -> 14:30 CST
	resCST := formatearFechaDesdeDB("2026-12-14 14:30:00", -360, loc)
	if resCST != "14/12/2026 14:30" {
		t.Fatalf("conversión desde CST incorrecta: %q", resCST)
	}
}

func TestAdminLoginYMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("ADMIN_USER", "jefe")
	t.Setenv("ADMIN_PASS", "secreto99")
	t.Setenv("ADMIN_TOKEN_SECRET", "clave-hmac-test")

	r := gin.New()
	r.POST("/api/admin/login", adminLogin)
	r.GET("/api/admin/protegida", requerirAdmin(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"usuario": c.GetString("admin_usuario")})
	})

	// 1. Credenciales incorrectas -> 401
	reqBad := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewBufferString(`{"usuario":"jefe","password":"mal"}`))
	reqBad.Header.Set("Content-Type", "application/json")
	wBad := httptest.NewRecorder()
	r.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusUnauthorized {
		t.Fatalf("se esperaba 401 con contraseña mala, fue %d", wBad.Code)
	}

	// 2. Sin token -> 401
	reqNoAuth := httptest.NewRequest(http.MethodGet, "/api/admin/protegida", nil)
	wNoAuth := httptest.NewRecorder()
	r.ServeHTTP(wNoAuth, reqNoAuth)
	if wNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("se esperaba 401 sin token, fue %d", wNoAuth.Code)
	}

	// 3. Login correcto -> 200 con token
	reqOK := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewBufferString(`{"usuario":"jefe","password":"secreto99"}`))
	reqOK.Header.Set("Content-Type", "application/json")
	wOK := httptest.NewRecorder()
	r.ServeHTTP(wOK, reqOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("se esperaba 200 en login válido, fue %d: %s", wOK.Code, wOK.Body.String())
	}

	var resp struct {
		Token   string `json:"token"`
		Usuario string `json:"usuario"`
	}
	if err := json.Unmarshal(wOK.Body.Bytes(), &resp); err != nil || resp.Token == "" || resp.Usuario != "jefe" {
		t.Fatalf("respuesta de login inválida: %s", wOK.Body.String())
	}

	// 4. Acceso con token válido -> 200
	reqAuth := httptest.NewRequest(http.MethodGet, "/api/admin/protegida", nil)
	reqAuth.Header.Set("Authorization", "Bearer "+resp.Token)
	wAuth := httptest.NewRecorder()
	r.ServeHTTP(wAuth, reqAuth)
	if wAuth.Code != http.StatusOK {
		t.Fatalf("se esperaba 200 con token válido, fue %d: %s", wAuth.Code, wAuth.Body.String())
	}
}

func TestAdminReiniciarHistorialAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("ADMIN_USER", "jefe")
	t.Setenv("ADMIN_PASS", "secreto99")
	t.Setenv("ADMIN_TOKEN_SECRET", "clave-hmac-test")

	r := gin.New()
	r.POST("/api/admin/reiniciar-historial", requerirAdmin(), adminReiniciarHistorial)

	// Sin token -> 401
	reqSinToken := httptest.NewRequest(http.MethodPost, "/api/admin/reiniciar-historial", bytes.NewBufferString(`{"password":"secreto99"}`))
	reqSinToken.Header.Set("Content-Type", "application/json")
	wSinToken := httptest.NewRecorder()
	r.ServeHTTP(wSinToken, reqSinToken)
	if wSinToken.Code != http.StatusUnauthorized {
		t.Fatalf("se esperaba 401 sin token, fue %d", wSinToken.Code)
	}

	// Token válido pero contraseña incorrecta -> 401
	token := generarTokenAdmin("jefe", time.Now())
	reqMalaPass := httptest.NewRequest(http.MethodPost, "/api/admin/reiniciar-historial", bytes.NewBufferString(`{"password":"incorrecta"}`))
	reqMalaPass.Header.Set("Content-Type", "application/json")
	reqMalaPass.Header.Set("Authorization", "Bearer "+token)
	wMalaPass := httptest.NewRecorder()
	r.ServeHTTP(wMalaPass, reqMalaPass)
	if wMalaPass.Code != http.StatusUnauthorized {
		t.Fatalf("se esperaba 401 con contraseña incorrecta, fue %d: %s", wMalaPass.Code, wMalaPass.Body.String())
	}
}

func assertCerca(t *testing.T, campo string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.005 {
		t.Fatalf("%s: esperado %.2f, obtuvo %.2f", campo, want, got)
	}
}

func TestCalculoFinancieroReporte(t *testing.T) {
	// Escenario 1: Efectivo $210 menú -> $201 cobrados (desc $9), Tarjeta $210 menú -> $210 cobrados ($0 propina) + 1 cancelada
	rep1 := ReporteVentasResponse{}
	oEfec := OrdenHistorico{ID: 1, Tipo: "Comedor", Estado: "Pagada", MetodoPago: "Efectivo", SubtotalMenu: 210, Total: 201}
	oTarj := OrdenHistorico{ID: 2, Tipo: "Para Llevar", Estado: "Pagada", MetodoPago: "Tarjeta", SubtotalMenu: 210, Total: 210}
	oCanc := OrdenHistorico{ID: 3, Tipo: "Comedor", Estado: "Cancelada", SubtotalMenu: 150, Total: 150}

	acumularOrdenEnReporte(&rep1, &oEfec)
	acumularOrdenEnReporte(&rep1, &oTarj)
	acumularOrdenEnReporte(&rep1, &oCanc)
	finalizarCalculosReporte(&rep1)

	if rep1.OrdenesPagadas != 2 || rep1.OrdenesCanceladas != 1 {
		t.Fatalf("conteo de órdenes incorrecto: pagadas=%d canceladas=%d", rep1.OrdenesPagadas, rep1.OrdenesCanceladas)
	}
	assertCerca(t, "oEfec.DescuentoEfectivo", oEfec.DescuentoEfectivo, 9.00)
	assertCerca(t, "oEfec.IngresoNeto", oEfec.IngresoNeto, 201.00)
	assertCerca(t, "oTarj.ComisionTerminal", oTarj.ComisionTerminal, 8.53)
	assertCerca(t, "oTarj.IngresoNeto", oTarj.IngresoNeto, 201.47)

	assertCerca(t, "rep1.TotalMenuBruto", rep1.TotalMenuBruto, 420.00)
	assertCerca(t, "rep1.TotalDescuentoEfectivo", rep1.TotalDescuentoEfectivo, 9.00)
	assertCerca(t, "rep1.TotalVendido", rep1.TotalVendido, 411.00)
	assertCerca(t, "rep1.Efectivo.Total", rep1.Efectivo.Total, 201.00)
	assertCerca(t, "rep1.Tarjeta.Total", rep1.Tarjeta.Total, 210.00)
	assertCerca(t, "rep1.TotalComisionTerminal", rep1.TotalComisionTerminal, 8.53)
	assertCerca(t, "rep1.TarjetaNeto", rep1.TarjetaNeto, 201.47)
	assertCerca(t, "rep1.IngresoNetoTotal", rep1.IngresoNetoTotal, 402.47)
	assertCerca(t, "rep1.IngresoNetoNegocio", rep1.IngresoNetoNegocio, 402.47)

	// Escenario 2: Con propina de $20 en tarjeta ($230 cobrados en terminal) + misma orden en efectivo
	rep2 := ReporteVentasResponse{}
	oEfec2 := OrdenHistorico{ID: 4, Tipo: "Comedor", Estado: "Pagada", MetodoPago: "Efectivo", SubtotalMenu: 210, Total: 201}
	oTarj2 := OrdenHistorico{ID: 5, Tipo: "Comedor", Estado: "Pagada", MetodoPago: "Tarjeta", SubtotalMenu: 210, Total: 230, Propina: 20}

	acumularOrdenEnReporte(&rep2, &oEfec2)
	acumularOrdenEnReporte(&rep2, &oTarj2)
	finalizarCalculosReporte(&rep2)

	assertCerca(t, "rep2.TotalVendido", rep2.TotalVendido, 431.00)
	assertCerca(t, "rep2.TotalComisionTerminal", rep2.TotalComisionTerminal, 9.34)
	assertCerca(t, "rep2.TarjetaNeto", rep2.TarjetaNeto, 220.66)
	assertCerca(t, "rep2.IngresoNetoTotal", rep2.IngresoNetoTotal, 421.66)
	assertCerca(t, "rep2.TotalPropinas", rep2.TotalPropinas, 20.00)
	assertCerca(t, "rep2.IngresoNetoNegocio", rep2.IngresoNetoNegocio, 401.66)
}

func TestCalculoFinancieroReporteMixto(t *testing.T) {
	rep := ReporteVentasResponse{}
	// Orden mixta: subtotal menú $500 -> $300 tarjeta + $30 propina = $330 tarjeta; $200 efectivo -> $192 (desc $8); total $522
	oMixto := OrdenHistorico{
		ID:           10,
		Tipo:         "Comedor",
		Estado:       "Pagada",
		MetodoPago:   "Mixto",
		SubtotalMenu: 500,
		Total:        522,
		Propina:      30,
		PagoEfectivo: 192,
		PagoTarjeta:  330,
	}
	// Orden histórica sin columnas pago_efectivo/pago_tarjeta (0, 0) en Efectivo
	oHist := OrdenHistorico{
		ID:           11,
		Tipo:         "Para Llevar",
		Estado:       "Pagada",
		MetodoPago:   "Efectivo",
		SubtotalMenu: 100,
		Total:        96,
	}

	acumularOrdenEnReporte(&rep, &oMixto)
	acumularOrdenEnReporte(&rep, &oHist)
	finalizarCalculosReporte(&rep)

	// Comisión 4.06% solo sobre los $330 de tarjeta = $13.40
	assertCerca(t, "oMixto.ComisionTerminal", oMixto.ComisionTerminal, 13.40)
	assertCerca(t, "oMixto.DescuentoEfectivo", oMixto.DescuentoEfectivo, 8.00)
	assertCerca(t, "oMixto.IngresoNeto", oMixto.IngresoNeto, 508.60)

	assertCerca(t, "oHist.PagoEfectivo", oHist.PagoEfectivo, 96.00)
	assertCerca(t, "oHist.PagoTarjeta", oHist.PagoTarjeta, 0.00)
	assertCerca(t, "oHist.DescuentoEfectivo", oHist.DescuentoEfectivo, 4.00)

	if rep.Efectivo.Cantidad != 2 || rep.Tarjeta.Cantidad != 1 {
		t.Fatalf("conteos esperados efec=2 tarj=1, obtuvo efec=%d tarj=%d", rep.Efectivo.Cantidad, rep.Tarjeta.Cantidad)
	}
	assertCerca(t, "rep.Efectivo.Total", rep.Efectivo.Total, 288.00)
	assertCerca(t, "rep.Tarjeta.Total", rep.Tarjeta.Total, 330.00)
	assertCerca(t, "rep.TotalComisionTerminal", rep.TotalComisionTerminal, 13.40)
	assertCerca(t, "rep.TarjetaNeto", rep.TarjetaNeto, 316.60)
	assertCerca(t, "rep.TotalDescuentoEfectivo", rep.TotalDescuentoEfectivo, 12.00)
	assertCerca(t, "rep.TotalVendido", rep.TotalVendido, 618.00)
	assertCerca(t, "rep.IngresoNetoTotal", rep.IngresoNetoTotal, 604.60)
	assertCerca(t, "rep.IngresoNetoNegocio", rep.IngresoNetoNegocio, 574.60)
}
