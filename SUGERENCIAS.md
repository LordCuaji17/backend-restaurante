# Sugerencias y Hoja de Ruta — Mariscos El Rinconcito

Este documento recopila las mejoras planeadas para el sistema (**Backend Go + App Android El Rinconcito**) organizadas por prioridad.

---

## 1. Mejoras prioritarias (Implementadas)

Estas tres funciones ya están implementadas en el Backend Go y en la App Android:

### 1.1 Notas rápidas por platillo — [x] Completado
- Permitir agregar indicaciones cortas a cada platillo al tomar el pedido (por ejemplo: *"sin cebolla"*, *"salsa aparte"*, *"término bien dorado"*, *"sin picante"*).
- Opciones rápidas tocando etiquetas predefinidas + campo breve de texto libre.
- Mostrar las notas en el detalle de la cuenta y debajo del platillo correspondiente al imprimir en la terminal.

### 1.2 Pago mixto / dividir cuenta — [x] Completado
- Permitir cobrar una misma orden combinando **Efectivo** y **Tarjeta** (muy común en mesas familiares).
- Regla de cálculo al dividir:
  - La parte cubierta en **Tarjeta** conserva el precio exacto de menú (más propina opcional en Point Smart).
  - La parte restante cubierta en **Efectivo** aplica el **4% de descuento redondeado hacia abajo**.
- Reflejar ambos montos separados en:
  - El **Histórico de Ventas** (Efectivo en caja, Tarjeta cobrada, comisión Point `4.06%` y ganancia neta libre).
  - El resumen de **Cuentas de hoy** y el ticket de **Corte del día**.

### 1.3 Cortes de días anteriores — [x] Completado
- Agregar una pantalla o sección para consultar el historial de cierres registrados en `cortes_dia` (fecha, hora, número de cuentas, efectivo, tarjeta, total vendido y folio de corte).
- Permitir abrir el detalle de cualquier corte pasado y **reimprimir** su ticket térmico desde la app.

---

## 2. Mejoras posibles (a evaluar en servicio real)

Funciones útiles para considerar después de operar 1 o 2 días reales con el sistema actual:

- **Calculadora de cambio en efectivo:** campo rápido *"Pago con $..."* dentro del modal de cobro para calcular el cambio al instante y evitar errores en hora pico.
- **Compartir resumen por WhatsApp:** botón en **Histórico de Ventas** y **Cuentas de hoy** para copiar o enviar el resumen financiero (ingresos totales, efectivo, tarjeta neta y ganancia libre) al grupo familiar en un toque.
- **Registro rápido de gastos del día:** captura simple de salidas de caja o compras de insumos (marisco, hielo, refrescos, gas) desde Admin para calcular **Utilidad real = Ganancia neta libre - Gastos**.
- **Comanda de cocina / barra:** impresión rápida de únicamente los platillos recién agregados (con sus notas y sin precios) para agilizar la preparación.

---

## 3. Checklist técnico previo a producción

1. **Cambiar `ADMIN_PASS` en Render:** definir la contraseña definitiva en las variables de entorno del servicio (sin usar la contraseña inicial por defecto).
2. **Evitar pausas en Render (arranque en frío):** si el servicio está en plan gratuito, configurar un monitor periódico (ej. UptimeRobot cada 10 min en horario de servicio) o usar plan Starter para evitar esperas de ~30–40 s en el primer cobro tras inactividad.
3. **Activar Auto-Deploy en Render:** habilitar el despliegue automático desde `main` para publicar futuras actualizaciones al instante sin despliegue manual.
4. **Reiniciar histórico en `$0.00`:** una vez concluidas las pruebas de campo, usar la opción **Reiniciar histórico en $0** desde el panel de Administrador para iniciar el registro real limpio.
