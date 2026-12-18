package main

import (
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestCobroTransferencia(t *testing.T) {
	for _, activo := range []bool{false, true} {
		cobro, err := calcularCobroOrdenConDescuento(1250, "Transferencia", 100, 0, activo)
		if err != nil {
			t.Fatalf("error inesperado en transferencia (descuento=%v): %v", activo, err)
		}
		if cobro.MetodoPago != "Transferencia" || cobro.TotalFinal != 1250 || cobro.PagoTransferencia != 1250 || cobro.PagoEfectivo != 0 || cobro.PagoTarjeta != 0 || cobro.DescuentoEfectivo != 0 {
			t.Fatalf("cobro transferencia inesperado (descuento=%v): %+v", activo, cobro)
		}
	}
}

func TestCalcularSaldosYLiquidacionEvento(t *testing.T) {
	// Caso 1: Menú Anterior (descuentoActivo = false) -> consumo 3000, anticipos 1000 -> saldo 2000
	saldo, exc, totEfec, descEfec := calcularSaldosEvento(3000, 1000, false)
	if saldo != 2000 || exc != 0 || totEfec != 2000 || descEfec != 0 {
		t.Fatalf("saldos menú anterior inesperados: saldo=%.2f exc=%.2f efec=%.2f desc=%.2f", saldo, exc, totEfec, descEfec)
	}

	cobroAntEfec, _, err := calcularLiquidacionEvento(3000, 1000, "Efectivo", 0, 0, false)
	if err != nil || cobroAntEfec.TotalFinal != 2000 || cobroAntEfec.PagoEfectivo != 2000 || cobroAntEfec.DescuentoEfectivo != 0 {
		t.Fatalf("liquidación efectivo menú anterior inesperada: %+v err=%v", cobroAntEfec, err)
	}

	// Caso 2: Menú Editorial (descuentoActivo = true) -> consumo 3000, anticipos 1000 -> saldo 2000
	// Efectivo aplica -4% solo al saldo (2000 * 0.96 = 1920, desc 80)
	saldoEd, excEd, totEfecEd, descEfecEd := calcularSaldosEvento(3000, 1000, true)
	if saldoEd != 2000 || excEd != 0 || totEfecEd != 1920 || descEfecEd != 80 {
		t.Fatalf("saldos menú editorial inesperados: saldo=%.2f exc=%.2f efec=%.2f desc=%.2f", saldoEd, excEd, totEfecEd, descEfecEd)
	}

	// Mixto sobre saldo 2000: $800 tarjeta (+$80 propina) + $1200 base efectivo (-4% = $1152, desc $48)
	cobroMixto, _, err := calcularLiquidacionEvento(3000, 1000, "Mixto", 80, 800, true)
	if err != nil {
		t.Fatalf("error liquidación mixta: %v", err)
	}
	if cobroMixto.PagoTarjeta != 880 || cobroMixto.PagoEfectivo != 1152 || cobroMixto.DescuentoEfectivo != 48 || cobroMixto.TotalFinal != 2032 {
		t.Fatalf("liquidación mixta editorial inesperada: %+v", cobroMixto)
	}

	// Transferencia sobre saldo 2000 -> $2000 exactos sin descuento
	cobroTrans, _, err := calcularLiquidacionEvento(3000, 1000, "Transferencia", 0, 0, true)
	if err != nil || cobroTrans.TotalFinal != 2000 || cobroTrans.PagoTransferencia != 2000 {
		t.Fatalf("liquidación transferencia inesperada: %+v err=%v", cobroTrans, err)
	}

	// Caso 3: Excedente de anticipos (consumo 800, anticipo 1000)
	cobroCubierto, excCub, err := calcularLiquidacionEvento(800, 1000, "Efectivo", 0, 0, true)
	if err != nil || excCub != 200 || cobroCubierto.MetodoPago != "Anticipo" || cobroCubierto.TotalFinal != 0 {
		t.Fatalf("evento cubierto por anticipo inesperado: %+v exc=%.2f err=%v", cobroCubierto, excCub, err)
	}

	// Caso 4: Saldo 0 pero cliente deja propina con tarjeta
	cobroSoloPropina, _, err := calcularLiquidacionEvento(1000, 1000, "Tarjeta", 150, 0, true)
	if err != nil || cobroSoloPropina.MetodoPago != "Tarjeta" || cobroSoloPropina.PagoTarjeta != 150 || cobroSoloPropina.TotalFinal != 150 {
		t.Fatalf("evento saldo 0 con propina inesperado: %+v err=%v", cobroSoloPropina, err)
	}
}

func TestReconciliacionReporteEventoYTransferencia(t *testing.T) {
	rep := ReporteVentasResponse{}

	// Día 1: Anticipo de $1,000 por Transferencia
	acumularAnticipoEnReporte(&rep, AnticipoResumenTurno{
		ID:           1,
		EventoID:     10,
		EventoTitulo: "Cumpleaños Ana",
		Monto:        1000,
		MetodoPago:   "Transferencia",
		Estado:       "Activo",
	})

	// Día 2: Evento consumió $2,500 en menú; anticipos = $1,000 -> saldo $1,500
	// Liquidado en Mixto (Menú Editorial): $500 Tarjeta + $1,000 base efectivo (-4% = $960, desc $40) => total liquidado $1,460
	ordEvento := OrdenHistorico{
		ID:                 77,
		Tipo:               "Evento",
		ClienteNombre:      "Cumpleaños Ana",
		Estado:             "Pagada",
		MetodoPago:         "Mixto",
		Total:              1460,
		PagoEfectivo:       960,
		PagoTarjeta:        500,
		SubtotalMenu:       2500,
		AnticiposAplicados: 1000,
	}
	acumularOrdenEnReporte(&rep, &ordEvento)
	finalizarCalculosReporte(&rep)

	if math.Abs(rep.TotalMenuBruto-2500) > 0.01 {
		t.Fatalf("TotalMenuBruto esperado 2500, obtenido %.2f", rep.TotalMenuBruto)
	}
	if math.Abs(rep.TotalDescuentoEfectivo-40) > 0.01 {
		t.Fatalf("TotalDescuentoEfectivo esperado 40, obtenido %.2f", rep.TotalDescuentoEfectivo)
	}
	if math.Abs(rep.TotalVendido-2460) > 0.01 {
		t.Fatalf("TotalVendido esperado 2460 (1000 ant + 1460 liq), obtenido %.2f", rep.TotalVendido)
	}
	if math.Abs(rep.Transferencia.Total-1000) > 0.01 || rep.Transferencia.Cantidad != 1 {
		t.Fatalf("Transferencia esperada 1000 (1), obtenida %+v", rep.Transferencia)
	}
	if math.Abs(rep.Eventos.Total-2460) > 0.01 || rep.Eventos.Cantidad != 1 {
		t.Fatalf("Eventos esperado 2460 (1), obtenido %+v", rep.Eventos)
	}
	if math.Abs(rep.Anticipos.Total-1000) > 0.01 || rep.Anticipos.Cantidad != 1 {
		t.Fatalf("Anticipos esperado 1000 (1), obtenido %+v", rep.Anticipos)
	}
	// Comisión MP solo sobre $500 tarjeta = 20.30 -> TarjetaNeto = 479.70
	// IngresoNetoNegocio = 960 + 479.70 + 1000 = 2439.70
	if math.Abs(rep.IngresoNetoNegocio-2439.70) > 0.01 {
		t.Fatalf("IngresoNetoNegocio esperado 2439.70, obtenido %.2f", rep.IngresoNetoNegocio)
	}
}

func validarAnchoTicket32(t *testing.T, raw string) {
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

func TestFormatearComprobanteEvento(t *testing.T) {
	fecha := time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC)

	// Reserva sin platillos aún y Menú Anterior (sin -4%)
	outVacio := formatearComprobanteEvento(EventoTicketData{
		EventoID:                4,
		OrdenID:                 55,
		Titulo:                  "Bautizo Familia López",
		FechaEvento:             "20/12/2026 14:30",
		Personas:                25,
		Estado:                  "Reservado",
		SubtotalConsumo:         0,
		Anticipos:               []AnticipoTicketLinea{{Monto: 1500, MetodoPago: "Transferencia"}},
		TotalAnticipos:          1500,
		SaldoPendiente:          0,
		ExcedenteAnticipo:       1500,
		DescuentoEfectivoActivo: false,
	}, fecha)
	validarAnchoTicket32(t, outVacio)
	vistaVacio := etiquetas.ReplaceAllString(strings.ReplaceAll(outVacio, "{br}", "\n"), "")
	if !strings.Contains(vistaVacio, "Sin platillos apartados aun") || !strings.Contains(vistaVacio, "SALDO A FAVOR:") {
		t.Fatalf("ticket reserva vacía inesperado:\n%s", vistaVacio)
	}

	// Reserva con platillos y Menú Editorial (-4% en efectivo activo)
	outEditorial := formatearComprobanteEvento(EventoTicketData{
		EventoID:    4,
		OrdenID:     55,
		Titulo:      "Bautizo Familia López",
		FechaEvento: "20/12/2026 14:30",
		Personas:    25,
		Estado:      "En curso",
		Lineas: []LineaTicket{
			{Nombre: "Camarones Empanizados", Categoria: "Camarones", Cantidad: 5, Subtotal: 1100},
			{Nombre: "Refresco 600 ml", Categoria: "Bebidas", Cantidad: 10, Subtotal: 450},
		},
		SubtotalConsumo:         1550,
		Anticipos:               []AnticipoTicketLinea{{Monto: 550, MetodoPago: "Efectivo"}},
		TotalAnticipos:          550,
		SaldoPendiente:          1000,
		DescuentoEfectivoActivo: true,
		TotalEfectivoSaldo:      960,
		DescuentoEfectivoSaldo:  40,
	}, fecha)
	validarAnchoTicket32(t, outEditorial)
	vistaEd := etiquetas.ReplaceAllString(strings.ReplaceAll(outEditorial, "{br}", "\n"), "")
	if !strings.Contains(vistaEd, "EFECTIVO (-4%):") || !strings.Contains(vistaEd, "$960.00") {
		t.Fatalf("ticket editorial debería mostrar descuento en efectivo:\n%s", vistaEd)
	}

	// Ticket de corte con Transferencia y Anticipos
	outCorte := formatearTicketCorteDia(9, ResumenCorteTicket{
		OrdenesPagadas:     5,
		TotalVendido:       4200,
		EfectivoCant:       2,
		EfectivoTotal:      1500,
		TarjetaCant:        2,
		TarjetaTotal:       1700,
		TransferenciaCant:  1,
		TransferenciaTotal: 1000,
		ComedorTotal:       2200,
		ParaLlevarTotal:    500,
		EventosTotal:       1500,
		AnticiposCant:      1,
		AnticiposTotal:     1000,
	}, fecha)
	validarAnchoTicket32(t, outCorte)
	vistaCorte := etiquetas.ReplaceAllString(strings.ReplaceAll(outCorte, "{br}", "\n"), "")
	if !strings.Contains(vistaCorte, "TRANSF. (1):") || !strings.Contains(vistaCorte, "ANTICIPOS (1):") || !strings.Contains(vistaCorte, "EVENTOS:") {
		t.Fatalf("ticket corte debería incluir transferencia, eventos y anticipos:\n%s", vistaCorte)
	}
}
