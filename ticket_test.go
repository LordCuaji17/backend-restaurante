package main

import (
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

var etiquetas = regexp.MustCompile(`\{/?[a-z]+\}`)

func TestCalcularTotalCobro(t *testing.T) {
	casosEfectivo := []struct {
		subtotal  float64
		totalEsp  float64
		descEsp   float64
	}{
		{235, 225, 10}, // 235 * 0.96 = 225.60 -> floor = 225
		{200, 192, 8},  // 200 * 0.96 = 192.00 -> floor = 192
		{735, 705, 30}, // 735 * 0.96 = 705.60 -> floor = 705
		{30, 28, 2},    // 30 * 0.96 = 28.80 -> floor = 28
		{0, 0, 0},
	}

	for _, c := range casosEfectivo {
		tot, desc := calcularTotalCobro(c.subtotal, "Efectivo", 15)
		if tot != c.totalEsp || desc != c.descEsp {
			t.Fatalf("efectivo %.2f: esperado (%.2f, %.2f), obtenido (%.2f, %.2f)",
				c.subtotal, c.totalEsp, c.descEsp, tot, desc)
		}
	}

	totTarj, descTarj := calcularTotalCobro(235, "Tarjeta", 0)
	if totTarj != 235 || descTarj != 0 {
		t.Fatalf("tarjeta sin propina: esperado (235, 0), obtenido (%.2f, %.2f)", totTarj, descTarj)
	}

	totTarjProp, descTarjProp := calcularTotalCobro(235, "Tarjeta", 24)
	if totTarjProp != 259 || descTarjProp != 0 {
		t.Fatalf("tarjeta con propina: esperado (259, 0), obtenido (%.2f, %.2f)", totTarjProp, descTarjProp)
	}
}

func TestFormatearTicketEfectivo(t *testing.T) {
	// 3 * 235 = 705 + 3 * 35 = 105 -> Subtotal = 810 -> -4% = 777.60 -> floor = $777.00 (desc $33)
	lineas := []LineaTicket{
		{Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 3, Subtotal: 705},
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 3, Subtotal: 105},
	}
	total, desc := calcularTotalCobro(810, "Efectivo", 0)
	out := formatearTicket("3", 1, "Comedor", "", lineas, "Efectivo", total, 0, desc, time.Date(2026, 12, 14, 16, 30, 0, 0, time.UTC))
	vista := strings.ReplaceAll(out, "{br}", "\n")
	vista = etiquetas.ReplaceAllString(vista, "")
	t.Log("\n" + vista)

	if !strings.Contains(vista, "SUBTOTAL:") || !strings.Contains(vista, "DESC. EFECTIVO (4%):") {
		t.Fatalf("falta desglose de descuento en efectivo:\n%s", vista)
	}
	if !strings.Contains(vista, "$777.00") || !strings.Contains(vista, "-$33.00") {
		t.Fatalf("importes de descuento/total inesperados:\n%s", vista)
	}
	for _, rawLine := range strings.Split(out, "{br}") {
		if rawLine == "" {
			continue
		}
		limpia := etiquetas.ReplaceAllString(rawLine, "")
		limite := anchoTicket
		if strings.Contains(rawLine, "{w}") {
			limite = anchoTicket / 2
		}
		if n := utf8.RuneCountInString(limpia); n > limite {
			t.Fatalf("línea excede %d caracteres (%d): %q", limite, n, limpia)
		}
	}
}

func TestFormatearTicketTarjeta(t *testing.T) {
	// Tarjeta cobra el precio exacto del menú: 3*235 + 3*35 = $810
	lineas := []LineaTicket{
		{Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 3, Subtotal: 705},
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 3, Subtotal: 105},
	}
	out := formatearTicket("3", 1, "Comedor", "", lineas, "Tarjeta", 810, 0, 0, time.Date(2026, 12, 14, 16, 30, 0, 0, time.UTC))
	vista := strings.ReplaceAll(out, "{br}", "\n")
	vista = etiquetas.ReplaceAllString(vista, "")
	t.Log("\n" + vista)
	if strings.Contains(vista, "DESC. EFECTIVO") {
		t.Fatalf("tarjeta no debe mostrar descuento en efectivo")
	}
}

func TestFormatearTicketTarjetaConPropina(t *testing.T) {
	// Cuenta comida: $810, Propina: 10% = $81.00 -> Total: $891.00
	lineas := []LineaTicket{
		{Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 3, Subtotal: 705},
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 3, Subtotal: 105},
	}
	out := formatearTicket("3", 1, "Comedor", "", lineas, "Tarjeta", 891, 81, 0, time.Date(2026, 12, 14, 16, 30, 0, 0, time.UTC))
	vista := strings.ReplaceAll(out, "{br}", "\n")
	vista = etiquetas.ReplaceAllString(vista, "")
	t.Log("\n" + vista)
}

func TestFormatearTicketParaLlevar(t *testing.T) {
	lineas := []LineaTicket{
		{Nombre: "Coctel Camarón Grande", Categoria: "Cocteles", Cantidad: 2, Subtotal: 400},
		{Nombre: "Mixiote de Mariscos", Categoria: "Especialidades", Cantidad: 1, Subtotal: 195},
	}
	total, desc := calcularTotalCobro(595, "Efectivo", 0)
	out := formatearTicket("15", 0, "Para Llevar", "Juan Pérez", lineas, "Efectivo", total, 0, desc, time.Date(2026, 12, 14, 16, 30, 0, 0, time.UTC))
	vista := strings.ReplaceAll(out, "{br}", "\n")
	vista = etiquetas.ReplaceAllString(vista, "")
	t.Log("\n" + vista)
}

func TestFormatearTicketAgrupadoPorCategoria(t *testing.T) {
	lineas := []LineaTicket{
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 2, Subtotal: 70},
		{Nombre: "Orden de Arroz", Categoria: "Órdenes Extra", Cantidad: 1, Subtotal: 65},
		{Nombre: "Filete Empanizado", Categoria: "Filetes", Cantidad: 1, Subtotal: 160},
		{Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 1, Subtotal: 235},
		{Nombre: "Camarones Al Ajillo", Categoria: "Camarones", Cantidad: 1, Subtotal: 220},
		{Nombre: "Filete A la Diabla", Categoria: "Filetes", Cantidad: 2, Subtotal: 350},
		{Nombre: "Plátanos con Crema", Categoria: "Postres", Cantidad: 1, Subtotal: 55},
		{Nombre: "Agua 500 ml", Categoria: "Bebidas", Cantidad: 1, Subtotal: 30},
	}
	copiaOriginal := append([]LineaTicket(nil), lineas...)

	out := formatearTicket("42", 2, "Comedor", "", lineas, "Tarjeta", 1185, 0, 0, time.Date(2026, 12, 14, 16, 30, 0, 0, time.UTC))
	vista := strings.ReplaceAll(out, "{br}", "\n")
	vistaLimpia := etiquetas.ReplaceAllString(vista, "")
	t.Log("\n" + vistaLimpia)

	// No debe mutar el slice original
	for i := range copiaOriginal {
		if lineas[i] != copiaOriginal[i] {
			t.Fatalf("formatearTicket mutó el slice original en índice %d", i)
		}
	}

	ordenEsperado := []string{
		"Piña Rellena",
		"Camarones Al",
		"Filete Empanizado",
		"Filete A la Diabla",
		"Plátanos con Crema",
		"Orden de Arroz",
		"Refresco 355 ml",
		"Agua 500 ml",
	}
	posAnterior := -1
	for _, nombre := range ordenEsperado {
		pos := strings.Index(vistaLimpia, nombre)
		if pos < 0 {
			t.Fatalf("falta el platillo %q en el ticket", nombre)
		}
		if pos <= posAnterior {
			t.Fatalf("orden incorrecto para %q (pos=%d, anterior=%d)", nombre, pos, posAnterior)
		}
		posAnterior = pos
	}

	for _, enc := range []string{"-- ESPECIALIDADES --", "-- CAMARONES --", "-- FILETES --", "-- POSTRES --", "-- ÓRDENES EXTRA --", "-- BEBIDAS --"} {
		if strings.Contains(vistaLimpia, enc) {
			t.Fatalf("no debe imprimir título de categoría %q en el ticket", enc)
		}
	}

	// Validar ancho máximo de columnas (32 normales, 16 con {w})
	for _, rawLine := range strings.Split(out, "{br}") {
		if rawLine == "" {
			continue
		}
		limpia := etiquetas.ReplaceAllString(rawLine, "")
		limite := anchoTicket
		if strings.Contains(rawLine, "{w}") {
			limite = anchoTicket / 2
		}
		if n := utf8.RuneCountInString(limpia); n > limite {
			t.Fatalf("línea excede %d caracteres (%d): %q", limite, n, limpia)
		}
	}
}

func TestFormatearTicketSinCategoria(t *testing.T) {
	lineas := []LineaTicket{
		{Nombre: "Platillo Sin Cat", Categoria: "", Cantidad: 1, Subtotal: 100},
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 1, Subtotal: 35},
	}
	out := formatearTicket("7", 1, "Comedor", "", lineas, "Tarjeta", 135, 0, 0, time.Date(2026, 12, 14, 16, 30, 0, 0, time.UTC))
	vista := etiquetas.ReplaceAllString(strings.ReplaceAll(out, "{br}", "\n"), "")

	if strings.Contains(vista, "-- ") {
		t.Fatalf("no debería imprimir encabezados de categoría en el ticket:\n%s", vista)
	}
	posSinCat := strings.Index(vista, "Platillo Sin Cat")
	posBebida := strings.Index(vista, "Refresco 355 ml")
	if posSinCat < 0 || posBebida < 0 || posSinCat > posBebida {
		t.Fatalf("orden inesperado de platillos en el ticket:\n%s", vista)
	}
}

func TestOrdenarItemsOrden(t *testing.T) {
	items := []ItemOrden{
		{ProductoID: 51, Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 2, Subtotal: 70},
		{ProductoID: 44, Nombre: "Orden de Arroz", Categoria: "Órdenes Extra", Cantidad: 1, Subtotal: 65},
		{ProductoID: 48, Nombre: "Plátanos con Crema", Categoria: "Postres", Cantidad: 1, Subtotal: 55},
		{ProductoID: 99, Nombre: "Tostada Especial", Categoria: "Tostadas", Cantidad: 1, Subtotal: 75},
		{ProductoID: 55, Nombre: "Cerveza", Categoria: "Personalizados", Cantidad: 1, Subtotal: 45},
		{ProductoID: 18, Nombre: "Filete Empanizado", Categoria: "Filetes", Cantidad: 1, Subtotal: 160},
		{ProductoID: 1, Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 1, Subtotal: 235},
		{ProductoID: 20, Nombre: "Filete A la Diabla", Categoria: "Filetes", Cantidad: 1, Subtotal: 175},
		{ProductoID: 52, Nombre: "Refresco 600 ml", Categoria: "Bebidas", Cantidad: 1, Subtotal: 45},
	}

	ordenarItemsOrden(items)

	ordenEsperado := []string{
		"Piña Rellena de Mariscos",
		"Filete Empanizado",
		"Filete A la Diabla",
		"Tostada Especial",
		"Cerveza",
		"Plátanos con Crema",
		"Orden de Arroz",
		"Refresco 355 ml",
		"Refresco 600 ml",
	}

	if len(items) != len(ordenEsperado) {
		t.Fatalf("longitud inesperada: %d", len(items))
	}
	for i, esperado := range ordenEsperado {
		if items[i].Nombre != esperado {
			t.Fatalf("posición %d: se esperaba %q, se obtuvo %q", i, esperado, items[i].Nombre)
		}
	}
}

func TestConsolidarItemsLote(t *testing.T) {
	entrada := []AgregarProductoRequest{
		{ProductoID: 1, Cantidad: 2},
		{ProductoID: 51, Cantidad: 1},
		{ProductoID: 1, Cantidad: 3},
		{ProductoID: 18, Cantidad: 1},
		{ProductoID: 51, Cantidad: 2},
	}

	res := consolidarItemsLote(entrada)
	if len(res) != 3 {
		t.Fatalf("se esperaban 3 productos consolidados, se obtuvieron %d", len(res))
	}

	esperados := []AgregarProductoRequest{
		{ProductoID: 1, Cantidad: 5},
		{ProductoID: 51, Cantidad: 3},
		{ProductoID: 18, Cantidad: 1},
	}
	for i, esp := range esperados {
		if res[i] != esp {
			t.Fatalf("índice %d: se esperaba %+v, se obtuvo %+v", i, esp, res[i])
		}
	}
}

func verificarAnchoLineasTicket(t *testing.T, raw string) {
	t.Helper()
	for _, rawLine := range strings.Split(raw, "{br}") {
		if rawLine == "" {
			continue
		}
		limpia := etiquetas.ReplaceAllString(rawLine, "")
		limite := anchoTicket
		if strings.Contains(rawLine, "{w}") {
			limite = anchoTicket / 2
		}
		if n := utf8.RuneCountInString(limpia); n > limite {
			t.Fatalf("línea excede %d caracteres (%d): %q", limite, n, limpia)
		}
	}
}

func TestFormatearPrecuenta(t *testing.T) {
	lineas := []LineaTicket{
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 2, Subtotal: 70},
		{Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 1, Subtotal: 235},
	}
	totTarj := 305.0
	totEfec, desc := calcularTotalCobro(totTarj, "Efectivo", 0)
	out := formatearPrecuenta("19", 2, "Comedor", "", lineas, totTarj, totEfec, desc, time.Date(2026, 12, 14, 16, 45, 0, 0, time.UTC))
	vista := etiquetas.ReplaceAllString(strings.ReplaceAll(out, "{br}", "\n"), "")
	t.Log("\n" + vista)

	for _, esperado := range []string{"*** PRE-CUENTA ***", "TOTAL TARJETA:", "EFECTIVO (-4%):", "$305.00", "$292.00", "Ahorra $13.00"} {
		if !strings.Contains(vista, esperado) {
			t.Fatalf("falta %q en pre-cuenta:\n%s", esperado, vista)
		}
	}
	if strings.Contains(vista, "-- ESPECIALIDADES --") || strings.Contains(vista, "-- BEBIDAS --") {
		t.Fatalf("la pre-cuenta no debe imprimir encabezados de categoría")
	}
	if strings.Index(vista, "Piña Rellena") > strings.Index(vista, "Refresco 355 ml") {
		t.Fatalf("bebidas debe ir al final en pre-cuenta")
	}
	verificarAnchoLineasTicket(t, out)
}

func TestFormatearTicketCorteDia(t *testing.T) {
	res := ResumenCorteTicket{
		OrdenesPagadas:    12,
		OrdenesCanceladas: 2,
		TotalVendido:      4520.00,
		EfectivoCant:      8,
		EfectivoTotal:     2810.00,
		TarjetaCant:       4,
		TarjetaTotal:      1710.00,
		ComedorTotal:      3600.00,
		ParaLlevarTotal:   920.00,
		TotalPropinas:     180.00,
	}
	out := formatearTicketCorteDia(7, res, time.Date(2026, 12, 14, 21, 30, 0, 0, time.UTC))
	vista := etiquetas.ReplaceAllString(strings.ReplaceAll(out, "{br}", "\n"), "")
	t.Log("\n" + vista)

	for _, esperado := range []string{"*** CORTE DEL DÍA ***", "Corte #7", "EFECTIVO (8):", "$2810.00", "TARJETA (4):", "$1710.00", "$4520.00"} {
		if !strings.Contains(vista, esperado) {
			t.Fatalf("falta %q en corte del día:\n%s", esperado, vista)
		}
	}
	verificarAnchoLineasTicket(t, out)
}

func TestNormalizarNota(t *testing.T) {
	if got := normalizarNota("  sin   cebolla\n\t salsa   aparte  "); got != "sin cebolla salsa aparte" {
		t.Fatalf("normalización inesperada: %q", got)
	}
	larga := strings.Repeat("a", 200)
	if got := normalizarNota(larga); len([]rune(got)) != 160 {
		t.Fatalf("longitud esperada 160, obtuvo %d", len([]rune(got)))
	}
}

func TestConsolidarItemsLoteConNotas(t *testing.T) {
	entrada := []AgregarProductoRequest{
		{ProductoID: 1, Cantidad: 1, Notas: " sin cebolla "},
		{ProductoID: 1, Cantidad: 2, Notas: "sin   cebolla"},
		{ProductoID: 1, Cantidad: 1, Notas: "bien dorado"},
		{ProductoID: 1, Cantidad: 3, Notas: ""},
	}
	res := consolidarItemsLote(entrada)
	if len(res) != 3 {
		t.Fatalf("se esperaban 3 líneas consolidadas, se obtuvieron %d: %+v", len(res), res)
	}
	if res[0].Cantidad != 3 || res[0].Notas != "sin cebolla" {
		t.Fatalf("índice 0 inesperado: %+v", res[0])
	}
	if res[1].Cantidad != 1 || res[1].Notas != "bien dorado" {
		t.Fatalf("índice 1 inesperado: %+v", res[1])
	}
	if res[2].Cantidad != 3 || res[2].Notas != "" {
		t.Fatalf("índice 2 inesperado: %+v", res[2])
	}
}

func TestCalcularCobroOrdenMixto(t *testing.T) {
	// Subtotal 500: $300 en tarjeta + $200 base efectivo -> efectivo $192 (desc $8), total $492
	c1, err := calcularCobroOrden(500, "Mixto", 0, 300)
	if err != nil {
		t.Fatalf("error inesperado en mixto sin propina: %v", err)
	}
	if c1.MetodoPago != "Mixto" || c1.PagoTarjeta != 300 || c1.PagoEfectivo != 192 || c1.DescuentoEfectivo != 8 || c1.TotalFinal != 492 {
		t.Fatalf("resultado mixto inesperado: %+v", c1)
	}

	// Subtotal 500: $300 tarjeta + $30 propina = $330 tarjeta, $200 efectivo -> $192, total $522
	c2, err := calcularCobroOrden(500, "Mixto", 30, 300)
	if err != nil {
		t.Fatalf("error inesperado en mixto con propina: %v", err)
	}
	if c2.PagoTarjeta != 330 || c2.PagoEfectivo != 192 || c2.DescuentoEfectivo != 8 || c2.Propina != 30 || c2.TotalFinal != 522 {
		t.Fatalf("resultado mixto con propina inesperado: %+v", c2)
	}

	// Casos inválidos
	for _, montoTarj := range []float64{0, -10, 500, 600} {
		if _, err := calcularCobroOrden(500, "Mixto", 0, montoTarj); err == nil {
			t.Fatalf("se esperaba error con montoTarjeta=%.2f", montoTarj)
		}
	}
	if _, err := calcularCobroOrden(500, "Cripto", 0, 0); err == nil {
		t.Fatalf("se esperaba error con método inválido")
	}
}

func TestFormatearTicketConNotas(t *testing.T) {
	lineas := []LineaTicket{
		{Nombre: "Camarones Al Ajillo", Categoria: "Camarones", Notas: "Sin cebolla, salsa aparte y muy bien dorados", Cantidad: 2, Subtotal: 440},
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Notas: "Sin hielo", Cantidad: 2, Subtotal: 70},
	}
	out := formatearTicket("12", 3, "Comedor", "", lineas, "Tarjeta", 510, 0, 0, time.Date(2026, 12, 15, 14, 0, 0, 0, time.UTC))
	vista := etiquetas.ReplaceAllString(strings.ReplaceAll(out, "{br}", "\n"), "")
	t.Log("\n" + vista)

	if !strings.Contains(vista, "* Sin cebolla") || !strings.Contains(vista, "* Sin hielo") {
		t.Fatalf("faltan notas en el ticket:\n%s", vista)
	}
	verificarAnchoLineasTicket(t, out)
}

func TestFormatearPrecuentaConNotas(t *testing.T) {
	lineas := []LineaTicket{
		{Nombre: "Filete Empanizado", Categoria: "Filetes", Notas: "Bien dorado, sin picante", Cantidad: 1, Subtotal: 160},
	}
	totEfec, desc := calcularTotalCobro(160, "Efectivo", 0)
	out := formatearPrecuenta("22", 1, "Comedor", "", lineas, 160, totEfec, desc, time.Date(2026, 12, 15, 14, 15, 0, 0, time.UTC))
	vista := etiquetas.ReplaceAllString(strings.ReplaceAll(out, "{br}", "\n"), "")

	if !strings.Contains(vista, "* Bien dorado") {
		t.Fatalf("falta nota en pre-cuenta:\n%s", vista)
	}
	verificarAnchoLineasTicket(t, out)
}

func TestFormatearTicketMixto(t *testing.T) {
	lineas := []LineaTicket{
		{Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 2, Subtotal: 470},
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 1, Subtotal: 30},
	}
	// Subtotal 500 -> Tarjeta 300 + propina 30 = 330; Efectivo 200 -> 192 (desc 8); Total 522
	cobro, err := calcularCobroOrden(500, "Mixto", 30, 300)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	out := formatearTicketConDesglose("31", 4, "Comedor", "", lineas, cobro.MetodoPago, cobro.TotalFinal, cobro.Propina, cobro.DescuentoEfectivo, cobro.PagoEfectivo, cobro.PagoTarjeta, time.Date(2026, 12, 15, 15, 0, 0, 0, time.UTC))
	vista := etiquetas.ReplaceAllString(strings.ReplaceAll(out, "{br}", "\n"), "")
	t.Log("\n" + vista)

	for _, esperado := range []string{"SUBTOTAL:", "DESC. EFECTIVO (4%):", "PROPINA:", "MÉTODO DE PAGO:", "Mixto", "TARJETA:", "$330.00", "EFECTIVO:", "$192.00", "$522.00"} {
		if !strings.Contains(vista, esperado) {
			t.Fatalf("falta %q en ticket mixto:\n%s", esperado, vista)
		}
	}
	verificarAnchoLineasTicket(t, out)

	// Sin propina
	cobroSinProp, err := calcularCobroOrden(500, "Mixto", 0, 300)
	if err != nil {
		t.Fatalf("error inesperado sin propina: %v", err)
	}
	outSinProp := formatearTicketConDesglose("32", 4, "Comedor", "", lineas, cobroSinProp.MetodoPago, cobroSinProp.TotalFinal, cobroSinProp.Propina, cobroSinProp.DescuentoEfectivo, cobroSinProp.PagoEfectivo, cobroSinProp.PagoTarjeta, time.Date(2026, 12, 15, 15, 5, 0, 0, time.UTC))
	vistaSinProp := etiquetas.ReplaceAllString(strings.ReplaceAll(outSinProp, "{br}", "\n"), "")
	if strings.Contains(vistaSinProp, "PROPINA:") {
		t.Fatalf("no debe mostrar PROPINA cuando es 0:\n%s", vistaSinProp)
	}
	verificarAnchoLineasTicket(t, outSinProp)
}

func TestCalcularCobroSinDescuentoEfectivo(t *testing.T) {
	// Efectivo sin descuento: cobra subtotal exacto
	totEfec, descEfec := calcularTotalCobroConDescuento(235, "Efectivo", 15, false)
	if totEfec != 235 || descEfec != 0 {
		t.Fatalf("efectivo sin descuento esperaba (235, 0), obtuvo (%.2f, %.2f)", totEfec, descEfec)
	}

	// Tarjeta sin descuento: subtotal + propina
	totTarj, descTarj := calcularTotalCobroConDescuento(235, "Tarjeta", 24, false)
	if totTarj != 259 || descTarj != 0 {
		t.Fatalf("tarjeta sin descuento esperaba (259, 0), obtuvo (%.2f, %.2f)", totTarj, descTarj)
	}

	// Mixto sin descuento: $300 tarjeta (+$30 propina) + $200 efectivo exacto
	cMix, err := calcularCobroOrdenConDescuento(500, "Mixto", 30, 300, false)
	if err != nil {
		t.Fatalf("error inesperado en mixto sin descuento: %v", err)
	}
	if cMix.PagoTarjeta != 330 || cMix.PagoEfectivo != 200 || cMix.DescuentoEfectivo != 0 || cMix.TotalFinal != 530 {
		t.Fatalf("resultado mixto sin descuento inesperado: %+v", cMix)
	}
}

func TestFormatearPrecuentaSinDescuento(t *testing.T) {
	lineas := []LineaTicket{
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 2, Subtotal: 60},
		{Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 1, Subtotal: 185},
	}
	totTarj := 245.0
	totEfec, desc := calcularTotalCobroConDescuento(totTarj, "Efectivo", 0, false)
	out := formatearPrecuenta("40", 1, "Comedor", "", lineas, totTarj, totEfec, desc, time.Date(2026, 12, 17, 14, 0, 0, 0, time.UTC))
	vista := etiquetas.ReplaceAllString(strings.ReplaceAll(out, "{br}", "\n"), "")

	for _, esperado := range []string{"*** PRE-CUENTA ***", "TOTAL A PAGAR:", "$245.00", "Efectivo o Tarjeta"} {
		if !strings.Contains(vista, esperado) {
			t.Fatalf("falta %q en pre-cuenta sin descuento:\n%s", esperado, vista)
		}
	}
	for _, prohibido := range []string{"-4%", "Ahorra", "TOTAL TARJETA:"} {
		if strings.Contains(vista, prohibido) {
			t.Fatalf("no debe mostrar %q en pre-cuenta sin descuento:\n%s", prohibido, vista)
		}
	}
	verificarAnchoLineasTicket(t, out)
}

func TestCatalogosPerfilesMenuConsistentes(t *testing.T) {
	anterior := platillosMenuAnterior()
	editorial := platillosMenuEditorial()
	if len(anterior) != 51 || len(editorial) != 51 {
		t.Fatalf("se esperaban 51 platillos en ambos perfiles, obtuvo anterior=%d editorial=%d", len(anterior), len(editorial))
	}

	desactivados := make(map[string]bool)
	for _, n := range platillosDesactivadosMenu() {
		desactivados[strings.ToLower(strings.TrimSpace(n))] = true
	}

	for i := range editorial {
		if anterior[i].Nombre != editorial[i].Nombre {
			t.Fatalf("nombre diferente en índice %d: anterior=%q editorial=%q", i, anterior[i].Nombre, editorial[i].Nombre)
		}
		if anterior[i].Categoria != editorial[i].Categoria {
			t.Fatalf("categoría diferente en índice %d (%s): anterior=%q editorial=%q", i, anterior[i].Nombre, anterior[i].Categoria, editorial[i].Categoria)
		}
		if anterior[i].Precio <= 0 || editorial[i].Precio <= 0 {
			t.Fatalf("precio inválido en %q: anterior=%.2f editorial=%.2f", anterior[i].Nombre, anterior[i].Precio, editorial[i].Precio)
		}
		if desactivados[strings.ToLower(strings.TrimSpace(anterior[i].Nombre))] {
			t.Fatalf("el platillo %q no debe estar activo y desactivado a la vez", anterior[i].Nombre)
		}
	}

	cfgAnt := configMenuParaPerfil(PerfilMenuAnterior)
	if cfgAnt.PerfilMenu != PerfilMenuAnterior || cfgAnt.DescuentoEfectivoActivo {
		t.Fatalf("config anterior inesperada: %+v", cfgAnt)
	}
	cfgEd := configMenuParaPerfil(PerfilMenuEditorial)
	if cfgEd.PerfilMenu != PerfilMenuEditorial || !cfgEd.DescuentoEfectivoActivo {
		t.Fatalf("config editorial inesperada: %+v", cfgEd)
	}
}
