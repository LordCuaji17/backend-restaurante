package main

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Ancho del ticket en caracteres (papel térmico de 58 mm ≈ 32 columnas).
const anchoTicket = 32

// LineaTicket es un renglón de la cuenta ya agrupado por producto y nota.
type LineaTicket struct {
	Nombre    string
	Categoria string
	Notas     string
	Cantidad  int
	Subtotal  float64
}

// normalizarNota limpia espacios y saltos de línea y limita la longitud de una nota de platillo.
func normalizarNota(s string) string {
	limpio := strings.Join(strings.Fields(s), " ")
	runas := []rune(limpio)
	if len(runas) > 160 {
		return strings.TrimSpace(string(runas[:160]))
	}
	return limpio
}

// normalizarCategoria estandariza una categoría para comparaciones y ordenamiento.
func normalizarCategoria(cat string) string {
	s := strings.ToLower(strings.TrimSpace(cat))
	reemplazos := strings.NewReplacer(
		"á", "a",
		"é", "e",
		"í", "i",
		"ó", "o",
		"ú", "u",
	)
	return reemplazos.Replace(s)
}

// prioridadCategoria devuelve el orden de aparición en listas y tickets,
// dejando extras y bebidas al final.
func prioridadCategoria(cat string) int {
	switch normalizarCategoria(cat) {
	case "especialidades":
		return 10
	case "camarones":
		return 20
	case "filetes":
		return 30
	case "mojarras":
		return 40
	case "caldos":
		return 50
	case "cocteles":
		return 60
	case "empanadas":
		return 70
	case "quesadillas":
		return 80
	case "":
		return 95
	case "personalizados":
		return 100
	case "postres":
		return 110
	case "ordenes extra", "extra", "extras":
		return 200
	case "bebidas", "bebida":
		return 300
	default:
		return 90
	}
}

func compararCategorias(a, b string) bool {
	pa, pb := prioridadCategoria(a), prioridadCategoria(b)
	if pa != pb {
		return pa < pb
	}
	return normalizarCategoria(a) < normalizarCategoria(b)
}

// ordenarLineasTicket agrupa las líneas del ticket por categoría manteniendo el orden interno.
func ordenarLineasTicket(lineas []LineaTicket) {
	sort.SliceStable(lineas, func(i, j int) bool {
		return compararCategorias(lineas[i].Categoria, lineas[j].Categoria)
	})
}

// ordenarItemsOrden agrupa los ítems de una orden con el mismo criterio que el ticket.
func ordenarItemsOrden(items []ItemOrden) {
	sort.SliceStable(items, func(i, j int) bool {
		return compararCategorias(items[i].Categoria, items[j].Categoria)
	})
}

// padDer rellena con espacios a la derecha hasta n caracteres (cuenta letras, no bytes).
func padDer(s string, n int) string {
	if l := utf8.RuneCountInString(s); l < n {
		return s + strings.Repeat(" ", n-l)
	}
	return s
}

// padIzq rellena con espacios a la izquierda hasta n caracteres.
func padIzq(s string, n int) string {
	if l := utf8.RuneCountInString(s); l < n {
		return strings.Repeat(" ", n-l) + s
	}
	return s
}

// partirTexto divide un nombre largo en varias líneas de hasta n caracteres, cortando en espacios.
func partirTexto(s string, n int) []string {
	var lineas []string
	actual := ""
	for _, palabra := range strings.Fields(s) {
		for utf8.RuneCountInString(palabra) > n { // palabra más larga que la columna
			r := []rune(palabra)
			if actual != "" {
				lineas = append(lineas, actual)
				actual = ""
			}
			lineas = append(lineas, string(r[:n]))
			palabra = string(r[n:])
		}
		switch {
		case actual == "":
			actual = palabra
		case utf8.RuneCountInString(actual)+1+utf8.RuneCountInString(palabra) <= n:
			actual += " " + palabra
		default:
			lineas = append(lineas, actual)
			actual = palabra
		}
	}
	if actual != "" {
		lineas = append(lineas, actual)
	}
	return lineas
}

// CobroCalculado concentra el resultado exacto de un cobro en Efectivo, Tarjeta, Transferencia o Mixto.
type CobroCalculado struct {
	MetodoPago        string
	TotalFinal        float64
	PagoEfectivo      float64
	PagoTarjeta       float64
	PagoTransferencia float64
	DescuentoEfectivo float64
	Propina           float64
}

// calcularTotalCobro calcula el total final y descuento en efectivo (4% redondeado hacia abajo).
// En tarjeta se cobra el precio exacto del menú más la propina opcional.
func calcularTotalCobro(subtotal float64, metodoPago string, propina float64) (totalFinal, descuentoEfectivo float64) {
	return calcularTotalCobroConDescuento(subtotal, metodoPago, propina, true)
}

// calcularTotalCobroConDescuento permite activar o desactivar el descuento del 4% en efectivo según el menú vigente.
func calcularTotalCobroConDescuento(subtotal float64, metodoPago string, propina float64, descuentoActivo bool) (totalFinal, descuentoEfectivo float64) {
	if subtotal < 0 {
		subtotal = 0
	}
	if propina < 0 {
		propina = 0
	}
	if strings.EqualFold(metodoPago, "Tarjeta") {
		return subtotal + propina, 0
	}
	if !descuentoActivo {
		return subtotal, 0
	}
	totalEfectivo := math.Floor(subtotal*0.96 + 1e-9)
	descuento := subtotal - totalEfectivo
	if descuento < 0 {
		descuento = 0
	}
	return totalEfectivo, descuento
}

// calcularCobroOrden calcula los montos finales para Efectivo, Tarjeta o Mixto.
func calcularCobroOrden(subtotal float64, metodoPago string, propina float64, montoTarjetaBase float64) (CobroCalculado, error) {
	return calcularCobroOrdenConDescuento(subtotal, metodoPago, propina, montoTarjetaBase, true)
}

// calcularCobroOrdenConDescuento calcula los montos finales respetando si el descuento en efectivo está activo.
func calcularCobroOrdenConDescuento(subtotal float64, metodoPago string, propina float64, montoTarjetaBase float64, descuentoActivo bool) (CobroCalculado, error) {
	sub := redondearCentavos(math.Max(0, subtotal))
	prop := redondearCentavos(math.Max(0, propina))

	switch strings.ToLower(strings.TrimSpace(metodoPago)) {
	case "", "efectivo":
		totEfec, desc := calcularTotalCobroConDescuento(sub, "Efectivo", 0, descuentoActivo)
		totEfec = redondearCentavos(totEfec)
		desc = redondearCentavos(desc)
		return CobroCalculado{
			MetodoPago:        "Efectivo",
			TotalFinal:        totEfec,
			PagoEfectivo:      totEfec,
			PagoTarjeta:       0,
			DescuentoEfectivo: desc,
			Propina:           0,
		}, nil

	case "tarjeta":
		totTarj := redondearCentavos(sub + prop)
		return CobroCalculado{
			MetodoPago:        "Tarjeta",
			TotalFinal:        totTarj,
			PagoEfectivo:      0,
			PagoTarjeta:       totTarj,
			PagoTransferencia: 0,
			DescuentoEfectivo: 0,
			Propina:           prop,
		}, nil

	case "transferencia":
		return CobroCalculado{
			MetodoPago:        "Transferencia",
			TotalFinal:        sub,
			PagoEfectivo:      0,
			PagoTarjeta:       0,
			PagoTransferencia: sub,
			DescuentoEfectivo: 0,
			Propina:           0,
		}, nil

	case "mixto":
		tarjBase := redondearCentavos(montoTarjetaBase)
		if sub <= 0 {
			return CobroCalculado{}, fmt.Errorf("la cuenta no tiene consumo para dividir")
		}
		if tarjBase <= 0 || tarjBase >= sub {
			return CobroCalculado{}, fmt.Errorf("el monto en tarjeta debe ser mayor a $0 y menor al subtotal ($%.2f)", sub)
		}
		baseEfectivo := redondearCentavos(sub - tarjBase)
		pagoEfec, desc := calcularTotalCobroConDescuento(baseEfectivo, "Efectivo", 0, descuentoActivo)
		pagoEfec = redondearCentavos(pagoEfec)
		desc = redondearCentavos(desc)
		pagoTarj := redondearCentavos(tarjBase + prop)
		totalFinal := redondearCentavos(pagoTarj + pagoEfec)
		return CobroCalculado{
			MetodoPago:        "Mixto",
			TotalFinal:        totalFinal,
			PagoEfectivo:      pagoEfec,
			PagoTarjeta:       pagoTarj,
			PagoTransferencia: 0,
			DescuentoEfectivo: desc,
			Propina:           prop,
		}, nil

	default:
		return CobroCalculado{}, fmt.Errorf("método de pago no válido (usa Efectivo, Tarjeta, Transferencia o Mixto)")
	}
}

// resolverMontosPagoOrden devuelve los montos en efectivo y tarjeta siendo compatible con registros históricos.
func resolverMontosPagoOrden(metodoPago string, total, pagoEfectivo, pagoTarjeta float64) (efec, tarj float64) {
	e, t, _ := resolverMontosPagoOrdenCompleto(metodoPago, total, pagoEfectivo, pagoTarjeta, 0)
	return e, t
}

// resolverMontosPagoOrdenCompleto devuelve los montos en efectivo, tarjeta y transferencia siendo compatible con registros históricos.
func resolverMontosPagoOrdenCompleto(metodoPago string, total, pagoEfectivo, pagoTarjeta, pagoTransferencia float64) (efec, tarj, trans float64) {
	if pagoEfectivo > 0 || pagoTarjeta > 0 || pagoTransferencia > 0 {
		return redondearCentavos(pagoEfectivo), redondearCentavos(pagoTarjeta), redondearCentavos(pagoTransferencia)
	}
	if strings.EqualFold(metodoPago, "Tarjeta") {
		return 0, redondearCentavos(total), 0
	}
	if strings.EqualFold(metodoPago, "Transferencia") {
		return 0, 0, redondearCentavos(total)
	}
	if strings.EqualFold(metodoPago, "Anticipo") {
		return 0, 0, 0
	}
	return redondearCentavos(total), 0, 0
}

// ResumenCorteTicket concentra los montos del turno para imprimir el corte del día.
type ResumenCorteTicket struct {
	OrdenesPagadas     int
	OrdenesCanceladas  int
	TotalVendido       float64
	EfectivoCant       int
	EfectivoTotal      float64
	TarjetaCant        int
	TarjetaTotal       float64
	TransferenciaCant  int
	TransferenciaTotal float64
	ComedorTotal       float64
	ParaLlevarTotal    float64
	EventosTotal       float64
	AnticiposCant      int
	AnticiposTotal     float64
	TotalPropinas      float64
}

func escribirEncabezadoYLineas(sb *strings.Builder, ordenID string, mesa int, tipo string, clienteNombre string, subtituloExtra string, lineas []LineaTicket, fecha time.Time) {
	const (
		colCant   = 5 // "  2 "
		colPrecio = 9 // "$1370.00" + margen
		colNombre = anchoTicket - colCant - colPrecio
	)
	izq := func(texto string) { sb.WriteString("{left}" + texto + "{/left}{br}") }
	sep := strings.Repeat("-", anchoTicket)

	sb.WriteString("{center}{w}{b}MARISCOS{/b}{/w}{/center}{br}")
	sb.WriteString("{center}{w}{b}EL RINCONCITO{/b}{/w}{/center}{br}")
	if subtituloExtra != "" {
		sb.WriteString("{center}{b}" + subtituloExtra + "{/b}{/center}{br}")
	}
	if tipo == "Para Llevar" {
		sb.WriteString("{center}{b}*** PARA LLEVAR ***{/b}{/center}{br}")
		if clienteNombre != "" {
			sb.WriteString(fmt.Sprintf("{center}Cliente: %s{/center}{br}", clienteNombre))
		}
		sb.WriteString(fmt.Sprintf("{center}Orden #%s{/center}{br}", ordenID))
	} else {
		sb.WriteString(fmt.Sprintf("{center}Mesa %d   Orden #%s{/center}{br}", mesa, ordenID))
	}
	sb.WriteString("{center}" + fecha.Format("02/01/2006 15:04") + "{/center}{br}")
	izq(sep)
	izq(padDer("CANT", colCant) + padDer("PRODUCTO", colNombre) + padIzq("IMPORTE", colPrecio))
	izq(sep)

	ordenadas := append([]LineaTicket(nil), lineas...)
	ordenarLineasTicket(ordenadas)

	for _, l := range ordenadas {
		partes := partirTexto(l.Nombre, colNombre)
		if len(partes) == 0 {
			partes = []string{""}
		}
		izq(padIzq(fmt.Sprintf("%d", l.Cantidad), colCant-1) + " " +
			padDer(partes[0], colNombre) + padIzq(fmt.Sprintf("$%.2f", l.Subtotal), colPrecio))
		for _, resto := range partes[1:] {
			// El resto del nombre queda confinado estrictamente a la columna de producto
			izq(strings.Repeat(" ", colCant) + padDer(resto, colNombre) + strings.Repeat(" ", colPrecio))
		}
		if nota := normalizarNota(l.Notas); nota != "" {
			for _, lineaNota := range partirTexto("* "+nota, anchoTicket-colCant) {
				izq(strings.Repeat(" ", colCant) + padDer(lineaNota, anchoTicket-colCant))
			}
		}
	}
	izq(sep)
}

// formatearTicket arma el texto con las etiquetas de Mercado Pago Point.
// Cada renglón mide exactamente anchoTicket caracteres para que las columnas queden alineadas.
func formatearTicket(ordenID string, mesa int, tipo string, clienteNombre string, lineas []LineaTicket, metodoPago string, total float64, propina float64, descuento float64, fecha time.Time) string {
	return formatearTicketConDesglose(ordenID, mesa, tipo, clienteNombre, lineas, metodoPago, total, propina, descuento, 0, 0, fecha)
}

func formatearTicketConDesglose(ordenID string, mesa int, tipo string, clienteNombre string, lineas []LineaTicket, metodoPago string, total float64, propina float64, descuento float64, pagoEfectivo float64, pagoTarjeta float64, fecha time.Time) string {
	var sb strings.Builder
	izq := func(texto string) { sb.WriteString("{left}" + texto + "{/left}{br}") }
	sep := strings.Repeat("-", anchoTicket)

	escribirEncabezadoYLineas(&sb, ordenID, mesa, tipo, clienteNombre, "", lineas, fecha)

	if descuento > 0 || propina > 0 {
		subtotalComida := redondearCentavos(total - propina + descuento)
		izq(padDer("SUBTOTAL:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", subtotalComida), 10))
		if descuento > 0 {
			izq(padDer("DESC. EFECTIVO (4%):", anchoTicket-10) + padIzq(fmt.Sprintf("-$%.2f", descuento), 10))
		}
		if propina > 0 {
			izq(padDer("PROPINA:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", propina), 10))
		}
		izq(sep)
	}
	sb.WriteString("{left}{b}{w}" + padDer("TOTAL", 6) + padIzq(fmt.Sprintf("$%.2f", total), anchoTicket/2-6) + "{/w}{/b}{/left}{br}")
	if metodoPago != "" {
		izq(padDer("MÉTODO DE PAGO:", anchoTicket-14) + padIzq(metodoPago, 14))
	}
	if pagoTarjeta > 0 && pagoEfectivo > 0 {
		izq(padDer("  TARJETA:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", pagoTarjeta), 10))
		izq(padDer("  EFECTIVO:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", pagoEfectivo), 10))
	}
	izq(sep)
	sb.WriteString("{br}{center}¡Gracias por su visita!{/center}{br}")
	sb.WriteString("{center}{s}Vuelva pronto{/s}{/center}{br}{br}{br}")
	return sb.String()
}

// formatearPrecuenta imprime los platillos y los totales (con o sin -4% en efectivo según menú activo) sin cobrar.
func formatearPrecuenta(ordenID string, mesa int, tipo string, clienteNombre string, lineas []LineaTicket, totalTarjeta, totalEfectivo, descuentoEfectivo float64, fecha time.Time) string {
	var sb strings.Builder
	izq := func(texto string) { sb.WriteString("{left}" + texto + "{/left}{br}") }
	sep := strings.Repeat("-", anchoTicket)

	escribirEncabezadoYLineas(&sb, ordenID, mesa, tipo, clienteNombre, "*** PRE-CUENTA ***", lineas, fecha)

	if descuentoEfectivo > 0.009 || math.Abs(totalTarjeta-totalEfectivo) > 0.009 {
		sb.WriteString("{left}{b}" + padDer("TOTAL TARJETA:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", totalTarjeta), 10) + "{/b}{/left}{br}")
		sb.WriteString("{left}{b}" + padDer("EFECTIVO (-4%):", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", totalEfectivo), 10) + "{/b}{/left}{br}")
		if descuentoEfectivo > 0 {
			sb.WriteString(fmt.Sprintf("{center}Ahorra $%.2f en efectivo{/center}{br}", descuentoEfectivo))
		}
	} else {
		sb.WriteString("{left}{b}" + padDer("TOTAL A PAGAR:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", totalTarjeta), 10) + "{/b}{/left}{br}")
		sb.WriteString("{center}Efectivo o Tarjeta{/center}{br}")
	}
	izq(sep)
	sb.WriteString("{center}{s}Pre-cuenta informativa{/s}{/center}{br}{br}{br}")
	return sb.String()
}

// formatearTicketCorteDia imprime el resumen de corte de caja al cerrar el día.
func formatearTicketCorteDia(corteID int64, r ResumenCorteTicket, fecha time.Time) string {
	var sb strings.Builder
	izq := func(texto string) { sb.WriteString("{left}" + texto + "{/left}{br}") }
	sep := strings.Repeat("-", anchoTicket)

	sb.WriteString("{center}{w}{b}MARISCOS{/b}{/w}{/center}{br}")
	sb.WriteString("{center}{w}{b}EL RINCONCITO{/b}{/w}{/center}{br}")
	sb.WriteString("{center}{b}*** CORTE DEL DÍA ***{/b}{/center}{br}")
	sb.WriteString(fmt.Sprintf("{center}Corte #%d{/center}{br}", corteID))
	sb.WriteString("{center}" + fecha.Format("02/01/2006 15:04") + "{/center}{br}")
	izq(sep)
	izq(padDer("PAGADAS:", anchoTicket-6) + padIzq(fmt.Sprintf("%d", r.OrdenesPagadas), 6))
	izq(padDer("CANCELADAS:", anchoTicket-6) + padIzq(fmt.Sprintf("%d", r.OrdenesCanceladas), 6))
	izq(sep)
	izq(padDer(fmt.Sprintf("EFECTIVO (%d):", r.EfectivoCant), anchoTicket-11) + padIzq(fmt.Sprintf("$%.2f", r.EfectivoTotal), 11))
	izq(padDer(fmt.Sprintf("TARJETA (%d):", r.TarjetaCant), anchoTicket-11) + padIzq(fmt.Sprintf("$%.2f", r.TarjetaTotal), 11))
	if r.TransferenciaTotal > 0 || r.TransferenciaCant > 0 {
		izq(padDer(fmt.Sprintf("TRANSF. (%d):", r.TransferenciaCant), anchoTicket-11) + padIzq(fmt.Sprintf("$%.2f", r.TransferenciaTotal), 11))
	}
	izq(sep)
	izq(padDer("COMEDOR:", anchoTicket-11) + padIzq(fmt.Sprintf("$%.2f", r.ComedorTotal), 11))
	izq(padDer("PARA LLEVAR:", anchoTicket-11) + padIzq(fmt.Sprintf("$%.2f", r.ParaLlevarTotal), 11))
	if r.EventosTotal > 0 {
		izq(padDer("EVENTOS:", anchoTicket-11) + padIzq(fmt.Sprintf("$%.2f", r.EventosTotal), 11))
	}
	if r.AnticiposTotal > 0 || r.AnticiposCant > 0 {
		izq(padDer(fmt.Sprintf("ANTICIPOS (%d):", r.AnticiposCant), anchoTicket-11) + padIzq(fmt.Sprintf("$%.2f", r.AnticiposTotal), 11))
	}
	if r.TotalPropinas > 0 {
		izq(padDer("PROPINAS:", anchoTicket-11) + padIzq(fmt.Sprintf("$%.2f", r.TotalPropinas), 11))
	}
	izq(sep)
	sb.WriteString("{left}{b}{w}" + padDer("TOTAL", 6) + padIzq(fmt.Sprintf("$%.2f", r.TotalVendido), anchoTicket/2-6) + "{/w}{/b}{/left}{br}")
	izq(sep)
	sb.WriteString("{center}{s}Cierre de turno{/s}{/center}{br}{br}{br}")
	return sb.String()
}

// AnticipoTicketLinea representa un abono recibido para mostrar en el ticket térmico del evento.
type AnticipoTicketLinea struct {
	Monto      float64
	MetodoPago string
	Fecha      string
}

// EventoTicketData concentra los datos de un evento para imprimir comprobante de reservación o liquidación.
type EventoTicketData struct {
	EventoID                int
	OrdenID                 int
	Titulo                  string
	FechaEvento             string
	Personas                int
	Estado                  string
	Lineas                  []LineaTicket
	SubtotalConsumo         float64
	Anticipos               []AnticipoTicketLinea
	TotalAnticipos          float64
	SaldoPendiente          float64
	ExcedenteAnticipo       float64
	DescuentoEfectivoActivo bool
	TotalEfectivoSaldo      float64
	DescuentoEfectivoSaldo  float64
	MetodoPagoFinal         string
	TotalLiquidado          float64
	PagoEfectivo            float64
	PagoTarjeta             float64
	PagoTransferencia       float64
	Propina                 float64
	DescuentoLiquidacion    float64
}

// formatearComprobanteEvento arma el ticket térmico de 58 mm para reservaciones, anticipos y liquidación de eventos.
func formatearComprobanteEvento(d EventoTicketData, fechaImpresion time.Time) string {
	const (
		colCant   = 5
		colPrecio = 9
		colNombre = anchoTicket - colCant - colPrecio
	)
	var sb strings.Builder
	izq := func(texto string) { sb.WriteString("{left}" + texto + "{/left}{br}") }
	sep := strings.Repeat("-", anchoTicket)

	sb.WriteString("{center}{w}{b}MARISCOS{/b}{/w}{/center}{br}")
	sb.WriteString("{center}{w}{b}EL RINCONCITO{/b}{/w}{/center}{br}")
	if strings.EqualFold(d.Estado, "Liquidado") {
		sb.WriteString("{center}{b}*** EVENTO LIQUIDADO ***{/b}{/center}{br}")
	} else {
		sb.WriteString("{center}{b}*** EVENTO / RESERVA ***{/b}{/center}{br}")
	}
	if strings.TrimSpace(d.Titulo) != "" {
		for _, linea := range partirTexto(d.Titulo, anchoTicket) {
			sb.WriteString("{center}{b}" + linea + "{/b}{/center}{br}")
		}
	}
	if strings.TrimSpace(d.FechaEvento) != "" {
		sb.WriteString("{center}Evento: " + d.FechaEvento + "{/center}{br}")
	}
	info := fmt.Sprintf("Evento #%d", d.EventoID)
	if d.Personas > 0 {
		info += fmt.Sprintf(" · %d pers.", d.Personas)
	}
	sb.WriteString("{center}" + info + "{/center}{br}")
	sb.WriteString("{center}Imp: " + fechaImpresion.Format("02/01/2006 15:04") + "{/center}{br}")
	izq(sep)

	if len(d.Lineas) == 0 {
		sb.WriteString("{center}(Sin platillos apartados aun){/center}{br}")
	} else {
		izq(padDer("CANT", colCant) + padDer("PRODUCTO", colNombre) + padIzq("IMPORTE", colPrecio))
		izq(sep)
		ordenadas := append([]LineaTicket(nil), d.Lineas...)
		ordenarLineasTicket(ordenadas)
		for _, l := range ordenadas {
			partes := partirTexto(l.Nombre, colNombre)
			if len(partes) == 0 {
				partes = []string{""}
			}
			izq(padIzq(fmt.Sprintf("%d", l.Cantidad), colCant-1) + " " +
				padDer(partes[0], colNombre) + padIzq(fmt.Sprintf("$%.2f", l.Subtotal), colPrecio))
			for _, resto := range partes[1:] {
				izq(strings.Repeat(" ", colCant) + padDer(resto, colNombre) + strings.Repeat(" ", colPrecio))
			}
			if nota := normalizarNota(l.Notas); nota != "" {
				for _, lineaNota := range partirTexto("* "+nota, anchoTicket-colCant) {
					izq(strings.Repeat(" ", colCant) + padDer(lineaNota, anchoTicket-colCant))
				}
			}
		}
	}
	izq(sep)

	izq(padDer("CONSUMO TOTAL:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", d.SubtotalConsumo), 10))
	if len(d.Anticipos) > 0 {
		for idx, a := range d.Anticipos {
			etq := fmt.Sprintf("ANT.%d (%s):", idx+1, a.MetodoPago)
			if len([]rune(etq)) > anchoTicket-10 {
				etq = fmt.Sprintf("ANT.%d:", idx+1)
			}
			izq(padDer(etq, anchoTicket-10) + padIzq(fmt.Sprintf("-$%.2f", a.Monto), 10))
		}
	}
	izq(padDer("TOTAL ANTICIPOS:", anchoTicket-10) + padIzq(fmt.Sprintf("-$%.2f", d.TotalAnticipos), 10))
	izq(sep)

	if strings.EqualFold(d.Estado, "Liquidado") {
		if d.DescuentoLiquidacion > 0 {
			izq(padDer("DESC. EFECTIVO (4%):", anchoTicket-10) + padIzq(fmt.Sprintf("-$%.2f", d.DescuentoLiquidacion), 10))
		}
		if d.Propina > 0 {
			izq(padDer("PROPINA:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", d.Propina), 10))
		}
		sb.WriteString("{left}{b}{w}" + padDer("LIQ.", 6) + padIzq(fmt.Sprintf("$%.2f", d.TotalLiquidado), anchoTicket/2-6) + "{/w}{/b}{/left}{br}")
		if d.MetodoPagoFinal != "" {
			izq(padDer("MÉTODO:", anchoTicket-14) + padIzq(d.MetodoPagoFinal, 14))
		}
		if d.PagoTarjeta > 0 && d.PagoEfectivo > 0 {
			izq(padDer("  TARJETA:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", d.PagoTarjeta), 10))
			izq(padDer("  EFECTIVO:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", d.PagoEfectivo), 10))
		}
		izq(sep)
		sb.WriteString("{br}{center}¡Gracias por su preferencia!{/center}{br}{br}{br}")
	} else {
		if d.ExcedenteAnticipo > 0 {
			sb.WriteString("{left}{b}" + padDer("SALDO A FAVOR:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", d.ExcedenteAnticipo), 10) + "{/b}{/left}{br}")
		} else if d.DescuentoEfectivoActivo && d.DescuentoEfectivoSaldo > 0.009 {
			sb.WriteString("{left}{b}" + padDer("SALDO TARJ/TRAN:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", d.SaldoPendiente), 10) + "{/b}{/left}{br}")
			sb.WriteString("{left}{b}" + padDer("EFECTIVO (-4%):", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", d.TotalEfectivoSaldo), 10) + "{/b}{/left}{br}")
		} else {
			sb.WriteString("{left}{b}" + padDer("SALDO PENDIENTE:", anchoTicket-10) + padIzq(fmt.Sprintf("$%.2f", d.SaldoPendiente), 10) + "{/b}{/left}{br}")
		}
		izq(sep)
		sb.WriteString("{center}{s}Comprobante de reservación{/s}{/center}{br}{br}{br}")
	}
	return sb.String()
}

// cargarEnv lee un archivo .env (CLAVE=valor) y define las variables que aún no existan.
// En la nube normalmente las variables ya vienen del entorno y este archivo no se usa.
func cargarEnv(ruta string) {
	datos, err := os.ReadFile(ruta)
	if err != nil {
		return
	}
	for _, linea := range strings.Split(string(datos), "\n") {
		linea = strings.TrimSpace(linea)
		if linea == "" || strings.HasPrefix(linea, "#") {
			continue
		}
		if k, v, ok := strings.Cut(linea, "="); ok {
			k = strings.TrimSpace(k)
			if os.Getenv(k) == "" {
				os.Setenv(k, strings.Trim(strings.TrimSpace(v), `"'`))
			}
		}
	}
}
