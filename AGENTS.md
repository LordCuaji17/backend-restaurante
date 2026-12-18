# Contexto del Proyecto — Mariscos El Rinconcito (Backend + App Android)

Este archivo proporciona el contexto completo del ecosistema **Mariscos El Rinconcito** para cualquier agente o sesión futura (Antigravity carga `AGENTS.md` automáticamente).

---

## 1. Ubicaciones de Proyectos y Herramientas

| Componente | Ruta exacta / URL | Notas |
|---|---|---|
| **Backend Go (este repo)** | `/home/lordcuaji17/Documents/backend-restaurante` | API REST en Go + Gin (`github.com:LordCuaji17/backend-restaurante.git`). |
| **App Android (Kotlin)** | `/home/lordcuaji17/AndroidStudioProjects/MeserosRinconcito` | App móvil de meseros (Kotlin + Retrofit + Material 3). |
| **Android SDK** | `/home/lordcuaji17/Android/Sdk` | Incluye `platform-tools/adb` para instalar APK. |
| **JDK de Android Studio** | `/snap/android-studio/current/jbr` | Usado por `./gradlew` si `JAVA_HOME` no está definido. |
| **Backend en Producción** | `https://backend-restaurante-b2a3.onrender.com` | Render Web Service (Virginia, US-East). |
| **Base de Datos Cloud** | TiDB Cloud Serverless (`db_restaurante`) | MySQL 8.0 compatible en `us-east-1` (`tls=true`). |
| **Terminal POS** | Mercado Pago Point Smart (`NEWLAND_N950__N950NCD300083779`) | Cobros con tarjeta e impresión térmica de 58 mm. |

> **Importante sobre Render / Dockerfile:** El [Dockerfile](./Dockerfile) copia el binario precompilado `./server` directamente (`COPY server .`). **Siempre** que modifiques código Go debes recompilar `server` antes de hacer `git commit` y `git push` a `origin main`:
> ```bash
> CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o server .
> ```
> Nunca guardes ni imprimas secretos reales de `.env` (`DB_DSN`, `MP_ACCESS_TOKEN`) en documentación ni commits.

---

## 2. Mapa de Archivos Clave

### Backend Go (`/home/lordcuaji17/Documents/backend-restaurante`)
- `main.go`: Rutas Gin, controladores de mesas/productos/órdenes, `cancelarOrden`, `agregarProductosLote`, `actualizarNotaDetalle`, `pagarOrden` (Efectivo, Tarjeta, Transferencia y Mixto), `cobrarEnTerminal`, `procesarImpresion`, `asegurarEsquema` (migración automática de `'Cancelada'`, `'Evento'`, `notas`, `pago_efectivo`, `pago_tarjeta`, `pago_transferencia`, `fecha_pago`, `configuracion_sistema`, tablas de eventos, etc.).
- `eventos.go` & `eventos_test.go`: Reservaciones y eventos con anticipos (`Efectivo`, `Tarjeta`, `Transferencia`), consumo abierto sobre una orden ligada, liquidación de saldo pendiente (Efectivo, Tarjeta, Transferencia o Mixto respetando el switch de descuento `-4%`), cancelación con retención o reembolso de anticipos, e impresión de comprobante.
- `menu_migration.go`: Catálogos del Menú Anterior y Menú Nuevo Editorial, tabla `configuracion_sistema` y endpoints del switch de perfil de menú (`GET /api/config/menu`, `POST /api/admin/menu/perfil`).
- `admin.go` & `admin_test.go`: Autenticación fija de administrador (`ADMIN_USER`/`ADMIN_PASS`, token HMAC 24 h), reporte histórico de ventas (`dia`, `semana`, `mes`, `rango`, `todo`, incluyendo anticipos y transferencias sin doble conteo) y CRUD de platillos.
- `ticket.go`: Formateo térmico 58 mm (32 columnas UTF-8) con etiquetas de Mercado Pago Point, agrupación/ordenamiento por categoría (`prioridadCategoria`, `ordenarLineasTicket`, `ordenarItemsOrden`, `formatearTicket`) y comprobantes de eventos (`formatearComprobanteEvento`).
- `ticket_test.go`: Pruebas unitarias de formato de tickets, agrupación por categoría y consolidación de lotes.
- `schema.sql` / `init.sql` / `seed_data.sql`: Esquema SQL de `mesas`, `ordenes`, `orden_detalles`, `productos` y catálogo inicial.
- `server`: Binario estático Linux desplegado en Render.

### App Android (`/home/lordcuaji17/AndroidStudioProjects/MeserosRinconcito/app/src/main`)
- `java/.../RetrofitClient.kt`: `BASE_URL` en Render y `readTimeout(120, TimeUnit.SECONDS)` para esperar el cobro en terminal Point Smart.
- `java/.../Models.kt` & `ApiService.kt` & `ApiHelper.kt`: DTOs, endpoints Retrofit y manejo centralizado de errores (`onError` + `onOk`).
- `java/.../CategoriaOrden.kt`: Prioridad y ordenamiento por categorías sincronizado con `ticket.go`.
- `java/.../PrecioHelper.kt`: Calculadora de precio base deseado a precio de menú en múltiplos de $5 (cubre `-4%` efectivo y `4.06%` Point Smart) y cálculo de división de **pago mixto** (`calcularPagoMixto`), usada en `AdminActivity`, `ProductosActivity` y `MesaActivity`.
- `java/.../NotaDialogHelper.kt` & `res/layout/dialog_nota_platillo.xml`: Diálogo de notas rápidas por platillo (etiquetas predefinidas + texto libre).
- `java/.../MainActivity.kt` & `res/layout/activity_main.xml`: Cuadrícula 2×2 de mesas + lista de pedidos Para Llevar.
- `java/.../ConfigMenu.kt`: Sincronización y respaldo local del perfil de menú activo (`anterior` vs. `editorial`) y si el descuento del 4% en efectivo está habilitado.
- `java/.../TicketPdfHelper.kt` & `res/xml/file_paths.xml`: Generación nativa en Android (`PdfDocument`) y envío por `FileProvider` + `ACTION_SEND` (WhatsApp) de tickets en PDF (pre-cuenta para pedidos en línea y comprobante pagado).
- `java/.../MesaActivity.kt` & `res/layout/activity_mesa.xml` & `ItemsAdapter.kt`: Detalle de cuenta agrupado por categoría, notas por platillo, stepper `-`/`+`, botón **Compartir PDF**, botón **Cancelar pedido** y modal de cobro Efectivo/Tarjeta/Mixto (`dialog_cobro.xml`).
- `java/.../ProductosActivity.kt` & `ProductosAdapter.kt` & `res/layout/activity_productos.xml` & `item_producto_grid.xml`: Catálogo POS con selección múltiple local, notas rápidas por platillo y envío en lote (`agregar-lote`), buscador y platillo fuera de menú (`dialog_producto_personalizado.xml`).
- `java/.../TurnoActivity.kt` & `res/layout/activity_turno.xml` & `res/layout/item_corte_dia.xml`: Cuentas del turno actual (incluyendo transferencias y anticipos de eventos), reapertura de efectivo, cierre de día e historial/reimpresión de cortes anteriores.
- `java/.../EventosActivity.kt` & `EventosAdapter.kt` & `res/layout/activity_eventos.xml` & `res/layout/item_evento.xml` & `res/layout/dialog_evento.xml`: Lista de eventos/reservaciones (Próximos / En curso e Historial) y alta de reservación con anticipo inicial opcional.
- `java/.../EventoDetalleActivity.kt` & `res/layout/activity_evento_detalle.xml` & `res/layout/dialog_anticipo.xml` & `res/layout/dialog_liquidar_evento.xml`: Detalle del evento, captura continua de platillos vía `ProductosActivity`, registro de anticipos, impresión/PDF por WhatsApp, cancelación (retener/reembolsar) y liquidación de saldo pendiente.

---

## 3. Endpoints de la API REST

| Método | Ruta | Uso |
|---|---|---|
| `GET` | `/api/mesas` | Lista mesas (`id`, `numero_mesa`, `estado`). |
| `GET` | `/api/productos` | Lista productos activos con `categoria`. |
| `GET` | `/api/mesas/:id/orden` | Orden abierta de la mesa (excluye `Pagada` y `Cancelada`), con ítems agrupados por categoría. |
| `GET` | `/api/ordenes/para-llevar` | Pedidos abiertos `Para Llevar` (excluye `Pagada` y `Cancelada`). |
| `GET` | `/api/ordenes/:id` | Detalle de orden con ítems ordenados por categoría. |
| `POST` | `/api/ordenes` | Abre orden de comedor (`mesa_id`) o para llevar (`tipo: "Para Llevar"`). |
| `POST` | `/api/ordenes/:id/agregar` | Agrega 1 producto (o suma cantidad si ya existe). |
| `POST` | `/api/ordenes/:id/agregar-lote` | Agrega múltiples productos en una sola transacción: `{"items": [{"producto_id": 1, "cantidad": 2, "notas": "..."}]}`. |
| `POST` | `/api/ordenes/:id/quitar` | Descuenta o elimina un producto de la orden abierta (`detalle_id` o `producto_id` + `notas`). |
| `POST` | `/api/ordenes/:id/agregar-personalizado` | Agrega platillo fuera de menú (con `notas` opcional y opción de guardar en `productos`). |
| `PATCH` | `/api/ordenes/:id/detalles/:detalle_id/nota` | Actualiza (o fusiona si coincide) la nota rápida de un renglón de la orden abierta. |
| `POST` | `/api/ordenes/:id/cancelar` | Marca orden abierta como `'Cancelada'` y libera la mesa si no tiene otras cuentas abiertas. |
| `POST` | `/api/ordenes/:id/pagar` | Cobra (`Efectivo`, `Tarjeta` o `Mixto` con `monto_tarjeta` en Point Smart), marca `Pagada`, libera mesa e imprime ticket. |
| `POST` | `/api/ordenes/:id/precuenta` | Imprime pre-cuenta informativa (Tarjeta y Efectivo -4%) sin cerrar la orden. |
| `POST` | `/api/ordenes/:id/reabrir` | Reabre cuenta pagada en efectivo del turno actual para agregar más platillos. |
| `POST` | `/api/ordenes/:id/imprimir` | Reimprime ticket térmico en la terminal. |
| `GET` | `/api/turno/actual` | Resumen y cuentas del turno actual aún sin corte de día. |
| `POST` | `/api/turno/cerrar` | Cierra el día (`cortes_dia`) e imprime ticket de corte en Point Smart. |
| `GET` | `/api/turno/cortes` | Lista los cortes de días anteriores registrados en `cortes_dia`. |
| `GET` | `/api/turno/cortes/:id` | Detalle financiero y cuentas incluidas de un corte pasado. |
| `POST` | `/api/turno/cortes/:id/imprimir` | Reimprime el ticket térmico de un corte de día anterior en Point Smart. |
| `GET` | `/api/eventos` | Lista eventos por filtro (`estado=activos\|historial\|todos`). |
| `POST` | `/api/eventos` | Crea reservación de evento (`orden` ligada y `anticipo_inicial` opcional). |
| `GET` | `/api/eventos/:id` | Detalle completo del evento (platillos, anticipos, saldos y regla `-4%` vigente). |
| `PUT` | `/api/eventos/:id` | Edita datos de reservación (título, fecha/hora, personas, teléfono, notas). |
| `PATCH` | `/api/eventos/:id/estado` | Alterna estado activo del evento (`Reservado` <-> `En curso`). |
| `POST` | `/api/eventos/:id/anticipos` | Registra anticipo (`Efectivo`, `Tarjeta` con Point Smart opcional o `Transferencia`). |
| `POST` | `/api/eventos/:id/liquidar` | Liquida el saldo pendiente del evento (`Efectivo`, `Tarjeta`, `Transferencia`, `Mixto` o `Anticipo`). |
| `POST` | `/api/eventos/:id/cancelar` | Cancela evento indicando si los anticipos se retienen (`retener`) o reembolsan (`reembolsar`). |
| `POST` | `/api/eventos/:id/imprimir` | Imprime comprobante de reservación o liquidación del evento en Point Smart. |
| `POST` | `/api/admin/login` | Inicia sesión admin fijo (`ADMIN_USER` / `ADMIN_PASS`), devuelve token Bearer 24 h. |
| `GET` | `/api/admin/reporte` | Reporte de ventas (`periodo=dia\|semana\|mes\|rango\|todo`, `desde`, `hasta`). |
| `GET` | `/api/admin/productos` | Lista todo el catálogo (activos e inactivos) para administración. |
| `POST` | `/api/admin/productos` | Crea un platillo nuevo en `productos`. |
| `PUT` | `/api/admin/productos/:id` | Actualiza nombre, precio, categoría y estado de un platillo. |
| `PATCH` | `/api/admin/productos/:id/estado` | Activa o desactiva un platillo sin eliminarlo. |
| `GET` | `/api/config/menu` | Devuelve el perfil de menú vigente (`anterior` o `editorial`) y si aplica `-4%` en efectivo. |
| `POST` | `/api/admin/menu/perfil` | Cambia el perfil de menú activo (`anterior` / `editorial`) actualizando precios y conservando desactivados los platillos retirados. |
| `POST` | `/api/admin/limpiar-pruebas` | Elimina todas las órdenes marcadas con `es_prueba = 1` y libera sus mesas. |
| `POST` | `/api/admin/reiniciar-historial` | Reinicia el histórico de ventas en `$0.00` validando `ADMIN_PASS`. |

---

## 4. Reglas de Negocio y Preferencias de UX

1. **Esquema de Precios (Menú Editorial + Descuento en Efectivo):**
   - Los precios guardados en `productos` corresponden al precio impreso del menú (precio con **Tarjeta**, sin recargos adicionales).
   - Al pagar en **Efectivo**, se aplica **4% de descuento sobre el total redondeado hacia abajo** (`math.Floor(subtotal * 0.96)`).
   - En **Pago Mixto** (`"Mixto"`), la parte cubierta con **Tarjeta** (`monto_tarjeta` + `propina` opcional) conserva el precio de menú en Point Smart y el monto restante cubierto en **Efectivo** aplica el **4% de descuento redondeado hacia abajo**; ambos montos (`pago_efectivo`, `pago_tarjeta`) se reflejan separados en turno actual, histórico (comisión 4.06% solo sobre `pago_tarjeta`) y ticket.
   - **Nunca** mostrar textos de "Comisión" al cliente en el ticket ni en el resumen de cobro.
   - Con tarjeta (total o mixto), primero se envía el cobro a Point Smart (`POST /v1/orders`) y se consulta hasta 90 s; solo si queda `processed` se marca `Pagada`, se libera la mesa y se imprime el ticket.
2. **Cancelación de pedidos:**
   - Tanto en mesa como para llevar, cancelar cambia `ordenes.estado` a `'Cancelada'` (conservando historial), sin cobrar ni imprimir ticket en $0, y libera la mesa si estaba ocupada por esa orden.
3. **Orden de categorías (en app y en ticket térmico):**
   - `Especialidades` -> `Camarones` -> `Filetes` -> `Mojarras` -> `Caldos` -> `Cocteles` -> `Empanadas` -> `Quesadillas` -> otras -> `Personalizados` -> `Postres` -> **`Órdenes Extra`** -> **`Bebidas`**.
   - El ticket térmico imprime los platillos agrupados y ordenados con ese mismo orden dentro de 32 columnas UTF-8, pero sin renglones de título `-- CATEGORÍA --` (mantiene el formato limpio); la app Android sí muestra encabezados visuales por categoría en pantalla.
4. **Estilo UI de la App Android:**
   - Interfaz limpia, directa y sin emojis innecesarios (usar íconos vectoriales XML o texto claro).
   - Botones de regreso (`Volver`) grandes y de alto contraste sobre encabezados de color.
   - Captura rápida de múltiples platillos sin llamadas de red por cada toque.

---

## 5. Comandos de Verificación y Despliegue

```bash
# 1. Probar y validar Backend Go
cd /home/lordcuaji17/Documents/backend-restaurante
go test -count=1 -v ./...
go vet ./...

# 2. Recompilar binario estático para Render (obligatorio tras editar Go)
CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o server .

# 3. Probar y compilar App Android (APK debug)
cd /home/lordcuaji17/AndroidStudioProjects/MeserosRinconcito
./gradlew testDebugUnitTest assembleDebug

# 4. Instalar APK en dispositivo conectado por ADB
/home/lordcuaji17/Android/Sdk/platform-tools/adb install -r app/build/outputs/apk/debug/app-debug.apk
```
