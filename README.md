# Backend Restaurante - Mariscos El Rinconcito

API REST en Go (Gin Framework) desplegada en la nube para el sistema POS y control de órdenes de meseros.

## 🚀 Despliegue en Producción (Cloud)
- **Servicio:** Render Web Service (Virginia, US-East).
- **URL Base:** `https://backend-restaurante-b2a3.onrender.com`
- **Base de Datos:** TiDB Cloud Serverless (MySQL 8.0 SSL).
- **Integración POS:** Mercado Pago Terminals API v1 (Point Smart).

## 🛠️ Variables de Entorno de Producción
Configuradas en el Dashboard de Render:
```env
PORT=8080
DB_DSN=b2thQBey2Je3Y3i.root:<PASSWORD>@tcp(gateway01.us-east-1.prod.aws.tidbcloud.com:4000)/db_restaurante?tls=true
MP_ACCESS_TOKEN=<TOKEN_PRODUCCION>
MP_TERMINAL_ID=NEWLAND_N950__N950NCD300083779
ADMIN_USER=admin
ADMIN_PASS=<CONTRASEÑA_ADMIN>
```

## 💳 Flujo de pago con tarjeta
`POST /api/ordenes/:id/pagar` con `{"metodo_pago": "Tarjeta"}`:
1. El backend crea la orden de cobro en la terminal Point Smart (`POST /v1/orders`) y espera hasta 90 s, consultando el estado cada 2 s.
2. Solo si el pago queda aprobado (`processed`) marca la orden como **Pagada**, libera la mesa e imprime el ticket.
3. Si el pago falla, se cancela, expira o se agota el tiempo, la orden **sigue abierta**, no se imprime ticket y responde `409` con el motivo. Al agotarse el tiempo el cobro se cancela para no bloquear la terminal.
4. Si la terminal tiene otro cobro pendiente, responde `409` pidiendo cancelarlo en la pantalla de la terminal.

El pago en efectivo aplica automáticamente **4% de descuento** sobre el total de la cuenta, redondeado hacia abajo al peso entero (`floor(subtotal * 0.96)`), mientras que con tarjeta se cobra el precio exacto del menú (sin recargos extra). También soporta **pago mixto (`"Mixto"`)**, donde la parte en tarjeta (`monto_tarjeta` + `propina` opcional) conserva el precio exacto de menú en Point Smart y el monto restante en efectivo recibe el 4% de descuento redondeado hacia abajo.

## 📋 Actualizaciones de órdenes y tickets
- **Cancelar pedido (`POST /api/ordenes/:id/cancelar`):** Marca una orden abierta (de mesa o para llevar) con estado `Cancelada` conservando el historial y libera la mesa automáticamente si no tiene otras cuentas abiertas. Al arrancar, `asegurarEsquema` agrega `'Cancelada'` a `ordenes.estado` en bases existentes.
- **Agregar varios platillos en lote (`POST /api/ordenes/:id/agregar-lote`):** Recibe `{"items": [{"producto_id": 1, "cantidad": 2, "notas": "..."}, ...]}` y los registra en una sola transacción devolviendo la orden actualizada.
- **Notas rápidas por platillo (`PATCH /api/ordenes/:id/detalles/:detalle_id/nota`):** Permite agregar o editar indicaciones cortas en cada platillo (`notas`), agrupando ítems idénticos por `(producto_id, notas)` y mostrándolas debajo del platillo tanto en la app como en el ticket térmico y la pre-cuenta.
- **Agrupación por categoría en orden y ticket:** `ItemOrden` incluye el campo `categoria` y tanto la lista de la orden (`GET /api/ordenes/:id`, `GET /api/mesas/:id/orden`) como el ticket impreso agrupan/ordenan los productos por especialidad/categoría dejando **Órdenes Extra** y **Bebidas** al final (en el ticket impreso sin títulos intermedios para mantener el diseño limpio).
- **Panel de Administrador (`/api/admin/*`):**
  - `POST /api/admin/login`: Autenticación fija configurable con `ADMIN_USER` / `ADMIN_PASS` (default `admin` / `rinconcito2026`), devuelve token HMAC con duración de 24 h.
  - `GET /api/admin/reporte`: Histórico de ventas por `periodo` (`dia`, `semana`, `mes`, `rango`, `todo`) con totales en Efectivo, Tarjeta, Comedor, Para Llevar, propinas, más vendidos y listado de órdenes.
  - `GET /api/admin/productos`, `POST /api/admin/productos`, `PUT /api/admin/productos/:id`, `PATCH /api/admin/productos/:id/estado`: Administración del catálogo (crear, editar y activar/desactivar platillos).
  - **Switch de Menú Activo (`GET /api/config/menu` y `POST /api/admin/menu/perfil`):** Permite alternar desde Admin entre **Menú Anterior** (precios antiguos, mismos importes en Efectivo/Tarjeta sin `-4%`, conservando desactivados los platillos retirados) y **Menú Nuevo Editorial** (precios nuevos + `-4%` en efectivo), sin alterar cuentas ya cobradas.
  - **Modo Pruebas y reinicio de histórico:** Las órdenes marcadas con `es_prueba: true` no entran al histórico real ni cobran tarjeta en la terminal Point Smart. Además incluye `POST /api/admin/limpiar-pruebas` y `POST /api/admin/reiniciar-historial` (con confirmación de contraseña) para dejar las ventas en `$0.00`.
- **Tickets en PDF desde Android (`TicketPdfHelper.kt`):** Permite compartir por WhatsApp tanto la **pre-cuenta en PDF** (ideal para pedidos en línea / para llevar antes de cobrar) como el **comprobante de pago en PDF** desde *Cuentas de hoy* e *Histórico de ventas*.
- **Pre-cuenta, reabrir efectivo, cierre de día y cortes anteriores (`turno.go`):**
  - `POST /api/ordenes/:id/precuenta`: Imprime ticket informativo con totales de **Tarjeta** y **Efectivo (-4%)** sin cerrar ni cobrar la orden.
  - `POST /api/ordenes/:id/reabrir`: Reabre cuentas pagadas únicamente en **Efectivo** del turno actual (restaurando el subtotal real para agregar más platillos).
  - `GET /api/turno/actual` y `POST /api/turno/cerrar`: Muestra el turno abierto y realiza el **corte del día** (con impresión térmica en Point Smart).
  - `GET /api/turno/cortes`, `GET /api/turno/cortes/:id` y `POST /api/turno/cortes/:id/imprimir`: Consulta el historial de cortes de días anteriores, su desglose financiero/cuentas y permite reimprimir el ticket térmico de cualquier corte pasado.
- **Eventos y Reservaciones con Anticipo (`eventos.go`, `EventosActivity.kt`, `EventoDetalleActivity.kt`):**
  - `GET /api/eventos`, `POST /api/eventos`, `GET /api/eventos/:id`, `PUT /api/eventos/:id`, `PATCH /api/eventos/:id/estado`: Gestión de reservaciones con fecha/hora, platillos apartados, seguimiento durante el evento (`Reservado` / `En curso`) y edición.
  - `POST /api/eventos/:id/anticipos`: Registra uno o varios anticipos en `Efectivo`, `Tarjeta` (opcional Point Smart) o `Transferencia`, reflejándose en el corte e histórico del día en que ingresan sin bloquear el cierre de días previos.
  - `POST /api/eventos/:id/liquidar`: Cobra únicamente el saldo pendiente (`Consumo - Anticipos`) en `Efectivo`, `Tarjeta`, `Transferencia`, `Mixto` o `Anticipo`, activando automáticamente el `-4%` en efectivo cuando el Menú Nuevo Editorial esté activo.
  - `POST /api/eventos/:id/cancelar` y `POST /api/eventos/:id/imprimir`: Cancelación con elección de retener o reembolsar anticipos, impresión térmica y comprobante PDF para WhatsApp.

## 📍 Ubicaciones locales y contexto completo
- **Backend Go:** `/home/lordcuaji17/Documents/backend-restaurante`
- **App Android (`MeserosRinconcito`):** `/home/lordcuaji17/AndroidStudioProjects/MeserosRinconcito`
- **APK debug generado:** `/home/lordcuaji17/AndroidStudioProjects/MeserosRinconcito/app/build/outputs/apk/debug/app-debug.apk`
- **Contexto completo para agentes (`Antigravity`):** Ver [AGENTS.md](./AGENTS.md).

> La app Android usa un timeout de lectura de 120 s para esperar el cobro. Tras cambiar `main.go` hay que recompilar el binario `server` (`CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o server .`) porque el Dockerfile lo copia directamente.
