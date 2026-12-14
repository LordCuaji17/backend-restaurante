package main

import (
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

var etiquetas = regexp.MustCompile(`\{/?[a-z]+\}`)

func TestFormatearTicketEfectivo(t *testing.T) {
	lineas := []LineaTicket{
		{Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 3, Subtotal: 555},
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 3, Subtotal: 90},
	}
	out := formatearTicket("3", 1, "Comedor", "", lineas, "Efectivo", 645, 0, time.Date(2026, 10, 24, 22, 40, 0, 0, time.UTC))
	vista := strings.ReplaceAll(out, "{br}", "\n")
	vista = etiquetas.ReplaceAllString(vista, "")
	t.Log("\n" + vista)
}

func TestFormatearTicketTarjeta(t *testing.T) {
	// En tarjeta los importes unitarios ya incluyen el cálculo con tarjeta
	// Piña normal $185 -> tarjeta Ceil(185/0.9594) = $193 -> 3 * 193 = $579
	// Refresco normal $30 -> tarjeta Ceil(30/0.9594) = $32 -> 3 * 32 = $96
	// Total = 579 + 96 = $675
	lineas := []LineaTicket{
		{Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 3, Subtotal: 579},
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 3, Subtotal: 96},
	}
	out := formatearTicket("3", 1, "Comedor", "", lineas, "Tarjeta", 675, 0, time.Date(2026, 10, 24, 22, 40, 0, 0, time.UTC))
	vista := strings.ReplaceAll(out, "{br}", "\n")
	vista = etiquetas.ReplaceAllString(vista, "")
	t.Log("\n" + vista)
}

func TestFormatearTicketTarjetaConPropina(t *testing.T) {
	// Cuenta comida: $675, Propina: 10% de $645 (normal) = $64.50 -> $65.00
	// Total cobrado: $740.00
	lineas := []LineaTicket{
		{Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 3, Subtotal: 579},
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 3, Subtotal: 96},
	}
	out := formatearTicket("3", 1, "Comedor", "", lineas, "Tarjeta", 740, 65, time.Date(2026, 10, 24, 22, 40, 0, 0, time.UTC))
	vista := strings.ReplaceAll(out, "{br}", "\n")
	vista = etiquetas.ReplaceAllString(vista, "")
	t.Log("\n" + vista)
}

func TestFormatearTicketParaLlevar(t *testing.T) {
	lineas := []LineaTicket{
		{Nombre: "Coctel de Camarón", Categoria: "Cocteles", Cantidad: 2, Subtotal: 280},
		{Nombre: "Tostada de Ceviche", Categoria: "Especialidades", Cantidad: 3, Subtotal: 135},
	}
	out := formatearTicket("15", 0, "Para Llevar", "Juan Pérez", lineas, "Efectivo", 415, 0, time.Date(2026, 10, 25, 8, 55, 0, 0, time.UTC))
	vista := strings.ReplaceAll(out, "{br}", "\n")
	vista = etiquetas.ReplaceAllString(vista, "")
	t.Log("\n" + vista)
}

func TestFormatearTicketAgrupadoPorCategoria(t *testing.T) {
	lineas := []LineaTicket{
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 2, Subtotal: 60},
		{Nombre: "Orden de Arroz", Categoria: "Órdenes Extra", Cantidad: 1, Subtotal: 50},
		{Nombre: "Filete Empanizado", Categoria: "Filetes", Cantidad: 1, Subtotal: 130},
		{Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 1, Subtotal: 185},
		{Nombre: "Camarones Al Ajillo", Categoria: "Camarones", Cantidad: 1, Subtotal: 170},
		{Nombre: "Filete A la Diabla", Categoria: "Filetes", Cantidad: 2, Subtotal: 280},
		{Nombre: "Plátanos con Crema", Categoria: "Postres", Cantidad: 1, Subtotal: 50},
		{Nombre: "Agua 500 ml", Categoria: "Bebidas", Cantidad: 1, Subtotal: 30},
	}
	copiaOriginal := append([]LineaTicket(nil), lineas...)

	out := formatearTicket("42", 2, "Comedor", "", lineas, "Efectivo", 955, 0, time.Date(2026, 12, 14, 14, 15, 0, 0, time.UTC))
	vista := strings.ReplaceAll(out, "{br}", "\n")
	vistaLimpia := etiquetas.ReplaceAllString(vista, "")
	t.Log("\n" + vistaLimpia)

	// No debe mutar el slice original
	for i := range copiaOriginal {
		if lineas[i] != copiaOriginal[i] {
			t.Fatalf("formatearTicket mutó el slice original en índice %d", i)
		}
	}

	encabezadosEsperados := []string{
		"-- ESPECIALIDADES --",
		"-- CAMARONES --",
		"-- FILETES --",
		"-- POSTRES --",
		"-- ÓRDENES EXTRA --",
		"-- BEBIDAS --",
	}
	posAnterior := -1
	for _, enc := range encabezadosEsperados {
		if c := strings.Count(vistaLimpia, enc); c != 1 {
			t.Fatalf("se esperaba que %q apareciera 1 vez, apareció %d", enc, c)
		}
		pos := strings.Index(vistaLimpia, enc)
		if pos <= posAnterior {
			t.Fatalf("orden incorrecto para %q (pos=%d, anterior=%d)", enc, pos, posAnterior)
		}
		posAnterior = pos
	}

	// Orden interno preservado dentro de Filetes y Bebidas
	if strings.Index(vistaLimpia, "Filete Empanizado") > strings.Index(vistaLimpia, "Filete A la Diabla") {
		t.Fatalf("no se preservó el orden interno en Filetes")
	}
	if strings.Index(vistaLimpia, "Refresco 355 ml") > strings.Index(vistaLimpia, "Agua 500 ml") {
		t.Fatalf("no se preservó el orden interno en Bebidas")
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
		{Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 1, Subtotal: 30},
	}
	out := formatearTicket("7", 1, "Comedor", "", lineas, "Efectivo", 130, 0, time.Date(2026, 12, 14, 14, 20, 0, 0, time.UTC))
	vista := etiquetas.ReplaceAllString(strings.ReplaceAll(out, "{br}", "\n"), "")

	if strings.Contains(vista, "--  --") || strings.Contains(vista, "-- --") {
		t.Fatalf("no debería imprimir encabezado vacío en el ticket:\n%s", vista)
	}
	if !strings.Contains(vista, "Platillo Sin Cat") || !strings.Contains(vista, "-- BEBIDAS --") {
		t.Fatalf("faltan platillos o encabezado esperado:\n%s", vista)
	}
}

func TestOrdenarItemsOrden(t *testing.T) {
	items := []ItemOrden{
		{ProductoID: 51, Nombre: "Refresco 355 ml", Categoria: "Bebidas", Cantidad: 2, Subtotal: 60},
		{ProductoID: 44, Nombre: "Orden de Arroz", Categoria: "Órdenes Extra", Cantidad: 1, Subtotal: 50},
		{ProductoID: 48, Nombre: "Plátanos con Crema", Categoria: "Postres", Cantidad: 1, Subtotal: 50},
		{ProductoID: 99, Nombre: "Tostada Especial", Categoria: "Tostadas", Cantidad: 1, Subtotal: 75},
		{ProductoID: 55, Nombre: "Cerveza", Categoria: "Personalizados", Cantidad: 1, Subtotal: 45},
		{ProductoID: 18, Nombre: "Filete Empanizado", Categoria: "Filetes", Cantidad: 1, Subtotal: 130},
		{ProductoID: 1, Nombre: "Piña Rellena de Mariscos", Categoria: "Especialidades", Cantidad: 1, Subtotal: 185},
		{ProductoID: 20, Nombre: "Filete A la Diabla", Categoria: "Filetes", Cantidad: 1, Subtotal: 140},
		{ProductoID: 52, Nombre: "Refresco 600 ml", Categoria: "Bebidas", Cantidad: 1, Subtotal: 35},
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
