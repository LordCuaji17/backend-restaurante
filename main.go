package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
)

// --- ESTRUCTURAS ---

type Producto struct {
	ID        int     `json:"id"`
	Nombre    string  `json:"nombre"`
	Precio    float64 `json:"precio"`
	Categoria string  `json:"categoria"`
	Activo    bool    `json:"activo"`
}

type Mesa struct {
	ID         int    `json:"id"`
	NumeroMesa int    `json:"numero_mesa"`
	Estado     string `json:"estado"`
}

type NuevaOrdenRequest struct {
	MesaID        int    `json:"mesa_id"`
	ClienteNombre string `json:"cliente_nombre"`
	Tipo          string `json:"tipo"` // "Comedor" o "Para Llevar"
	EsPrueba      bool   `json:"es_prueba"`
}

type AgregarProductoRequest struct {
	ProductoID int    `json:"producto_id" binding:"required"`
	Cantidad   int    `json:"cantidad" binding:"required,min=1"`
	Notas      string `json:"notas"`
}

type AgregarProductosLoteRequest struct {
	Items []AgregarProductoRequest `json:"items" binding:"required,min=1,dive"`
}

type AgregarPersonalizadoRequest struct {
	Nombre      string  `json:"nombre" binding:"required"`
	Precio      float64 `json:"precio" binding:"required"`
	Cantidad    int     `json:"cantidad"`
	GuardarMenu bool    `json:"guardar_menu"`
	Notas       string  `json:"notas"`
}

type ActualizarNotaDetalleRequest struct {
	Notas string `json:"notas"`
}

type PagarOrdenRequest struct {
	MetodoPago   string  `json:"metodo_pago" binding:"required"` // "Efectivo", "Tarjeta" o "Mixto"
	Imprimir     bool    `json:"imprimir"`
	Propina      float64 `json:"propina"`
	MontoTarjeta float64 `json:"monto_tarjeta"`
}

type QuitarProductoRequest struct {
	ProductoID int    `json:"producto_id"`
	Cantidad   int    `json:"cantidad"`
	DetalleID  int    `json:"detalle_id"`
	Notas      string `json:"notas"`
}

type ItemOrden struct {
	DetalleID  int     `json:"detalle_id"`
	ProductoID int     `json:"producto_id"`
	Nombre     string  `json:"nombre"`
	Categoria  string  `json:"categoria"`
	Notas      string  `json:"notas"`
	Cantidad   int     `json:"cantidad"`
	Subtotal   float64 `json:"subtotal"`
}

type OrdenParaLlevar struct {
	ID            int     `json:"id"`
	ClienteNombre string  `json:"cliente_nombre"`
	Total         float64 `json:"total"`
	Hora          string  `json:"hora"`
	CantidadItems int     `json:"cantidad_items"`
	EsPrueba      bool    `json:"es_prueba"`
}

type OrdenResponse struct {
	OrdenID       int         `json:"orden_id"`
	MesaID        int         `json:"mesa_id"`
	NumeroMesa    int         `json:"numero_mesa"`
	Tipo          string      `json:"tipo"`
	ClienteNombre string      `json:"cliente_nombre"`
	Estado        string      `json:"estado"`
	Total         float64     `json:"total"`
	EsPrueba      bool        `json:"es_prueba"`
	Items         []ItemOrden `json:"items"`
}

var db *sql.DB

func main() {
	cargarEnv(".env")
	var err error

	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		log.Fatal("Falta la variable de entorno DB_DSN (ver .env.example)")
	}

	db, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal("Error al abrir la base de datos:", err)
	}
	defer db.Close()

	if err = db.Ping(); err != nil {
		log.Fatal("Error al conectar con MariaDB:", err)
	}
	fmt.Println("Conexión a MariaDB exitosa")
	asegurarEsquema(db)

	router := gin.Default()

	// Rutas de la API
	router.GET("/api/config/menu", getConfigMenu)
	router.GET("/api/productos", getProductos)
	router.GET("/api/mesas", getMesas)
	router.POST("/api/ordenes", crearOrden)
	router.GET("/api/ordenes/para-llevar", getOrdenesParaLlevar)
	router.POST("/api/ordenes/:id/agregar", agregarProducto)
	router.POST("/api/ordenes/:id/agregar-lote", agregarProductosLote)
	router.POST("/api/ordenes/:id/quitar", quitarProducto)
	router.POST("/api/ordenes/:id/agregar-personalizado", agregarProductoPersonalizado)
	router.PATCH("/api/ordenes/:id/detalles/:detalle_id/nota", actualizarNotaDetalle)
	router.POST("/api/ordenes/:id/cancelar", cancelarOrden)
	router.POST("/api/ordenes/:id/precuenta", imprimirPrecuenta)
	router.POST("/api/ordenes/:id/reabrir", reabrirOrden)
	router.POST("/api/ordenes/:id/imprimir", imprimirTicket)
	router.GET("/api/turno/actual", getTurnoActual)
	router.POST("/api/turno/cerrar", cerrarDia)
	router.GET("/api/turno/cortes", getCortesAnteriores)
	router.GET("/api/turno/cortes/:id", getDetalleCorte)
	router.POST("/api/turno/cortes/:id/imprimir", reimprimirCorte)
	router.GET("/api/mesas/:id/orden", getOrdenAbierta)
	router.GET("/api/ordenes/:id", getOrden)
	router.POST("/api/ordenes/:id/pagar", pagarOrden)

	// Eventos y reservaciones con anticipo
	router.GET("/api/eventos", getEventos)
	router.POST("/api/eventos", crearEvento)
	router.GET("/api/eventos/:id", getEventoDetalle)
	router.PUT("/api/eventos/:id", actualizarEvento)
	router.PATCH("/api/eventos/:id/estado", cambiarEstadoEvento)
	router.POST("/api/eventos/:id/anticipos", registrarAnticipoEvento)
	router.POST("/api/eventos/:id/liquidar", liquidarEvento)
	router.POST("/api/eventos/:id/cancelar", cancelarEvento)
	router.POST("/api/eventos/:id/imprimir", imprimirEvento)

	// Panel de Administrador (histórico y gestión de platillos)
	router.POST("/api/admin/login", adminLogin)
	admin := router.Group("/api/admin", requerirAdmin())
	{
		admin.GET("/reporte", adminGetReporte)
		admin.GET("/productos", adminGetProductos)
		admin.POST("/productos", adminCrearProducto)
		admin.PUT("/productos/:id", adminActualizarProducto)
		admin.PATCH("/productos/:id/estado", adminCambiarEstadoProducto)
		admin.POST("/menu/perfil", adminCambiarPerfilMenu)
		admin.POST("/limpiar-pruebas", adminLimpiarPruebas)
		admin.POST("/reiniciar-historial", adminReiniciarHistorial)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	router.Run("0.0.0.0:" + port)
}

// asegurarColumna agrega una columna si no existe aún en la tabla indicada.
func asegurarColumna(db *sql.DB, tabla, columna, definicion string) {
	var existe int
	err := db.QueryRow(`
		SELECT COUNT(*)
		FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE()
		  AND TABLE_NAME = ?
		  AND COLUMN_NAME = ?`, tabla, columna).Scan(&existe)
	if err != nil {
		log.Printf("Aviso: no se pudo verificar la columna %s.%s: %v", tabla, columna, err)
		return
	}
	if existe == 0 {
		query := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", tabla, columna, definicion)
		if _, err := db.Exec(query); err != nil {
			log.Printf("Aviso: no se pudo agregar %s.%s: %v", tabla, columna, err)
		}
	}
}

// asegurarEsquema actualiza ordenes y orden_detalles en bases existentes de forma idempotente.
func asegurarEsquema(db *sql.DB) {
	var columnType string
	err := db.QueryRow(`
		SELECT COLUMN_TYPE
		FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE()
		  AND TABLE_NAME = 'ordenes'
		  AND COLUMN_NAME = 'estado'`).Scan(&columnType)
	if err != nil {
		log.Printf("Aviso: no se pudo verificar el esquema de ordenes.estado: %v", err)
	} else if !strings.Contains(strings.ToLower(columnType), "cancelada") {
		if _, err := db.Exec("ALTER TABLE ordenes MODIFY COLUMN estado ENUM('Abierta','Impresa','Pagada','Cancelada') DEFAULT 'Abierta'"); err != nil {
			log.Printf("Aviso: no se pudo actualizar ordenes.estado con 'Cancelada': %v", err)
		}
	}

	var tipoColumnType string
	err = db.QueryRow(`
		SELECT COLUMN_TYPE
		FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE()
		  AND TABLE_NAME = 'ordenes'
		  AND COLUMN_NAME = 'tipo'`).Scan(&tipoColumnType)
	if err != nil {
		log.Printf("Aviso: no se pudo verificar el esquema de ordenes.tipo: %v", err)
	} else if !strings.Contains(strings.ToLower(tipoColumnType), "evento") {
		if _, err := db.Exec("ALTER TABLE ordenes MODIFY COLUMN tipo ENUM('Comedor','Para Llevar','Evento') DEFAULT 'Comedor'"); err != nil {
			log.Printf("Aviso: no se pudo actualizar ordenes.tipo con 'Evento': %v", err)
		}
	}

	asegurarColumna(db, "ordenes", "es_prueba", "TINYINT(1) NOT NULL DEFAULT 0")

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS cortes_dia (
			id INT AUTO_INCREMENT PRIMARY KEY,
			fecha_cierre DATETIME DEFAULT CURRENT_TIMESTAMP,
			ordenes_pagadas INT DEFAULT 0,
			ordenes_canceladas INT DEFAULT 0,
			total_vendido DECIMAL(10,2) DEFAULT 0.00,
			total_efectivo DECIMAL(10,2) DEFAULT 0.00,
			total_tarjeta DECIMAL(10,2) DEFAULT 0.00,
			total_propinas DECIMAL(10,2) DEFAULT 0.00
		)`); err != nil {
		log.Printf("Aviso: no se pudo verificar tabla cortes_dia: %v", err)
	}

	asegurarColumna(db, "ordenes", "corte_id", "INT DEFAULT NULL")
	asegurarColumna(db, "orden_detalles", "notas", "VARCHAR(200) NOT NULL DEFAULT ''")
	asegurarColumna(db, "ordenes", "pago_efectivo", "DECIMAL(10,2) NOT NULL DEFAULT 0.00")
	asegurarColumna(db, "ordenes", "pago_tarjeta", "DECIMAL(10,2) NOT NULL DEFAULT 0.00")
	asegurarColumna(db, "ordenes", "pago_transferencia", "DECIMAL(10,2) NOT NULL DEFAULT 0.00")
	asegurarColumna(db, "ordenes", "fecha_pago", "DATETIME DEFAULT NULL")

	asegurarColumna(db, "cortes_dia", "total_transferencia", "DECIMAL(10,2) NOT NULL DEFAULT 0.00")
	asegurarColumna(db, "cortes_dia", "total_anticipos", "DECIMAL(10,2) NOT NULL DEFAULT 0.00")
	asegurarColumna(db, "cortes_dia", "cantidad_anticipos", "INT NOT NULL DEFAULT 0")

	asegurarEsquemaEventos(db)
	inicializarPerfilMenu(db)
}

// verificarOrdenAbierta valida dentro de una transacción que la orden exista y siga modificable.
func verificarOrdenAbierta(tx *sql.Tx, ordenID string) (int, string) {
	var estado string
	err := tx.QueryRow("SELECT estado FROM ordenes WHERE id = ? FOR UPDATE", ordenID).Scan(&estado)
	if err == sql.ErrNoRows {
		return http.StatusNotFound, "La orden no existe"
	}
	if err != nil {
		return http.StatusInternalServerError, "Error al consultar la orden"
	}
	switch estado {
	case "Pagada":
		return http.StatusConflict, "La orden ya fue pagada"
	case "Cancelada":
		return http.StatusConflict, "La orden ya fue cancelada"
	default:
		return 0, ""
	}
}

// registrarDetalleOrden suma o inserta un producto (agrupado por nota) dentro de orden_detalles.
func registrarDetalleOrden(tx *sql.Tx, ordenID string, productoID int64, cantidad int, precioUnitario, subtotal float64, notas string) error {
	notaLimpia := normalizarNota(notas)
	var detalleID int
	err := tx.QueryRow("SELECT id FROM orden_detalles WHERE orden_id = ? AND producto_id = ? AND COALESCE(notas, '') = ? LIMIT 1 FOR UPDATE",
		ordenID, productoID, notaLimpia).Scan(&detalleID)
	if err == nil {
		_, err = tx.Exec("UPDATE orden_detalles SET cantidad = cantidad + ?, subtotal = subtotal + ? WHERE id = ?",
			cantidad, subtotal, detalleID)
		return err
	}
	if err == sql.ErrNoRows {
		_, err = tx.Exec("INSERT INTO orden_detalles (orden_id, producto_id, cantidad, precio_unitario, subtotal, notas) VALUES (?, ?, ?, ?, ?, ?)",
			ordenID, productoID, cantidad, precioUnitario, subtotal, notaLimpia)
		return err
	}
	return err
}

// consolidarItemsLote combina cantidades de productos repetidos con la misma nota conservando el orden inicial.
func consolidarItemsLote(items []AgregarProductoRequest) []AgregarProductoRequest {
	type claveLote struct {
		productoID int
		notas      string
	}
	indices := make(map[claveLote]int, len(items))
	consolidados := make([]AgregarProductoRequest, 0, len(items))
	for _, item := range items {
		item.Notas = normalizarNota(item.Notas)
		clave := claveLote{productoID: item.ProductoID, notas: item.Notas}
		if idx, existe := indices[clave]; existe {
			consolidados[idx].Cantidad += item.Cantidad
		} else {
			indices[clave] = len(consolidados)
			consolidados = append(consolidados, item)
		}
	}
	return consolidados
}

// --- CONTROLADORES ---

func getProductos(c *gin.Context) {
	rows, err := db.Query("SELECT id, nombre, precio, categoria, activo FROM productos WHERE activo = TRUE")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar los productos"})
		return
	}
	defer rows.Close()

	var productos []Producto
	for rows.Next() {
		var p Producto
		if err := rows.Scan(&p.ID, &p.Nombre, &p.Precio, &p.Categoria, &p.Activo); err != nil {
			continue
		}
		productos = append(productos, p)
	}
	c.JSON(http.StatusOK, productos)
}

func getMesas(c *gin.Context) {
	rows, err := db.Query("SELECT id, numero_mesa, estado FROM mesas")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar las mesas"})
		return
	}
	defer rows.Close()

	var mesas []Mesa
	for rows.Next() {
		var m Mesa
		if err := rows.Scan(&m.ID, &m.NumeroMesa, &m.Estado); err != nil {
			continue
		}
		mesas = append(mesas, m)
	}
	c.JSON(http.StatusOK, mesas)
}

func crearOrden(c *gin.Context) {
	var req NuevaOrdenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos para la orden"})
		return
	}

	if req.Tipo == "" {
		if req.MesaID > 0 {
			req.Tipo = "Comedor"
		} else {
			req.Tipo = "Para Llevar"
		}
	}

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al procesar la orden"})
		return
	}

	var ordenID int64
	if req.Tipo == "Para Llevar" {
		res, err := tx.Exec("INSERT INTO ordenes (mesa_id, cliente_nombre, tipo, estado, total, es_prueba) VALUES (NULL, ?, 'Para Llevar', 'Abierta', 0.00, ?)", req.ClienteNombre, req.EsPrueba)
		if err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo crear la orden para llevar"})
			return
		}
		ordenID, _ = res.LastInsertId()
	} else {
		res, err := tx.Exec("INSERT INTO ordenes (mesa_id, cliente_nombre, tipo, estado, total, es_prueba) VALUES (?, ?, 'Comedor', 'Abierta', 0.00, ?)", req.MesaID, req.ClienteNombre, req.EsPrueba)
		if err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo crear la orden"})
			return
		}
		ordenID, _ = res.LastInsertId()

		_, err = tx.Exec("UPDATE mesas SET estado = 'Ocupada' WHERE id = ?", req.MesaID)
		if err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo actualizar la mesa"})
			return
		}
	}

	tx.Commit()

	c.JSON(http.StatusOK, gin.H{
		"mensaje":        "Cuenta abierta exitosamente",
		"orden_id":       ordenID,
		"mesa_id":        req.MesaID,
		"tipo":           req.Tipo,
		"cliente_nombre": req.ClienteNombre,
		"es_prueba":      req.EsPrueba,
	})
}

func getOrdenesParaLlevar(c *gin.Context) {
	rows, err := db.Query(`
		SELECT o.id, COALESCE(o.cliente_nombre, ''), o.total,
		       DATE_FORMAT(o.fecha_creacion, '%H:%i'),
		       COALESCE(SUM(od.cantidad), 0),
		       COALESCE(o.es_prueba, 0)
		FROM ordenes o
		LEFT JOIN orden_detalles od ON o.id = od.orden_id
		WHERE o.tipo = 'Para Llevar' AND o.estado NOT IN ('Pagada', 'Cancelada')
		GROUP BY o.id, o.cliente_nombre, o.total, o.fecha_creacion, o.es_prueba
		ORDER BY o.id DESC`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar pedidos para llevar"})
		return
	}
	defer rows.Close()

	var lista []OrdenParaLlevar
	for rows.Next() {
		var o OrdenParaLlevar
		if err := rows.Scan(&o.ID, &o.ClienteNombre, &o.Total, &o.Hora, &o.CantidadItems, &o.EsPrueba); err == nil {
			lista = append(lista, o)
		}
	}
	if lista == nil {
		lista = []OrdenParaLlevar{}
	}
	c.JSON(http.StatusOK, lista)
}

func agregarProducto(c *gin.Context) {
	ordenID := c.Param("id")

	var req AgregarProductoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Faltan datos del producto o cantidad"})
		return
	}

	var precioUnitario float64
	err := db.QueryRow("SELECT precio FROM productos WHERE id = ?", req.ProductoID).Scan(&precioUnitario)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "El producto no existe en el menú"})
		return
	}

	subtotal := precioUnitario * float64(req.Cantidad)

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno de base de datos"})
		return
	}

	if status, msg := verificarOrdenAbierta(tx, ordenID); status != 0 {
		tx.Rollback()
		c.JSON(status, gin.H{"error": msg})
		return
	}

	// Si el producto con la misma nota ya está en la cuenta, se suma a esa línea en vez de duplicarla
	if err = registrarDetalleOrden(tx, ordenID, int64(req.ProductoID), req.Cantidad, precioUnitario, subtotal, req.Notas); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo registrar el platillo"})
		return
	}

	_, err = tx.Exec("UPDATE ordenes SET total = total + ? WHERE id = ?", subtotal, ordenID)
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo actualizar el total de la cuenta"})
		return
	}

	if err = tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar el cambio en la cuenta"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje":  "Platillo agregado a la orden",
		"subtotal": subtotal,
	})
}

func agregarProductosLote(c *gin.Context) {
	ordenIDStr := c.Param("id")
	ordenID, err := strconv.Atoi(ordenIDStr)
	if err != nil || ordenID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de orden inválido"})
		return
	}

	var req AgregarProductosLoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Debes enviar al menos un platillo con cantidad válida"})
		return
	}

	consolidados := consolidarItemsLote(req.Items)

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno de base de datos"})
		return
	}

	if status, msg := verificarOrdenAbierta(tx, ordenIDStr); status != 0 {
		tx.Rollback()
		c.JSON(status, gin.H{"error": msg})
		return
	}

	var subtotalTotal float64
	var cantidadTotal int
	for _, item := range consolidados {
		var precioUnitario float64
		err := tx.QueryRow("SELECT precio FROM productos WHERE id = ?", item.ProductoID).Scan(&precioUnitario)
		if err == sql.ErrNoRows {
			tx.Rollback()
			c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("El producto %d no existe en el menú", item.ProductoID)})
			return
		}
		if err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el producto"})
			return
		}

		subtotalItem := precioUnitario * float64(item.Cantidad)
		if err := registrarDetalleOrden(tx, ordenIDStr, int64(item.ProductoID), item.Cantidad, precioUnitario, subtotalItem, item.Notas); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudieron registrar los platillos"})
			return
		}

		subtotalTotal += subtotalItem
		cantidadTotal += item.Cantidad
	}

	if _, err := tx.Exec("UPDATE ordenes SET total = total + ? WHERE id = ?", subtotalTotal, ordenID); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo actualizar el total de la cuenta"})
		return
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar la actualización de la cuenta"})
		return
	}

	resp := gin.H{
		"mensaje":         "Platillos agregados a la orden",
		"items_agregados": len(consolidados),
		"cantidad_total":  cantidadTotal,
		"subtotal":        subtotalTotal,
	}
	if ordenActualizada, err := cargarOrden(ordenID); err == nil {
		resp["orden"] = ordenActualizada
	}
	c.JSON(http.StatusOK, resp)
}

func quitarProducto(c *gin.Context) {
	ordenID := c.Param("id")

	var req QuitarProductoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Faltan datos del producto a quitar"})
		return
	}
	if req.DetalleID <= 0 && req.ProductoID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Debes indicar detalle_id o producto_id"})
		return
	}

	cant := req.Cantidad
	if cant <= 0 {
		cant = 1
	}

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	if status, msg := verificarOrdenAbierta(tx, ordenID); status != 0 {
		tx.Rollback()
		c.JSON(status, gin.H{"error": msg})
		return
	}

	var detalleID int
	var cantidadActual int
	var precioUnitario float64
	notaReq := normalizarNota(req.Notas)
	switch {
	case req.DetalleID > 0:
		err = tx.QueryRow("SELECT id, cantidad, precio_unitario FROM orden_detalles WHERE id = ? AND orden_id = ? LIMIT 1 FOR UPDATE",
			req.DetalleID, ordenID).Scan(&detalleID, &cantidadActual, &precioUnitario)
	case notaReq != "":
		err = tx.QueryRow("SELECT id, cantidad, precio_unitario FROM orden_detalles WHERE orden_id = ? AND producto_id = ? AND COALESCE(notas, '') = ? LIMIT 1 FOR UPDATE",
			ordenID, req.ProductoID, notaReq).Scan(&detalleID, &cantidadActual, &precioUnitario)
	default:
		err = tx.QueryRow("SELECT id, cantidad, precio_unitario FROM orden_detalles WHERE orden_id = ? AND producto_id = ? ORDER BY id DESC LIMIT 1 FOR UPDATE",
			ordenID, req.ProductoID).Scan(&detalleID, &cantidadActual, &precioUnitario)
	}
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"error": "El platillo no está en la orden"})
		return
	}

	aRestar := cant
	if aRestar > cantidadActual {
		aRestar = cantidadActual
	}
	montoRestar := precioUnitario * float64(aRestar)

	if cantidadActual > aRestar {
		_, err = tx.Exec("UPDATE orden_detalles SET cantidad = cantidad - ?, subtotal = subtotal - ? WHERE id = ?",
			aRestar, montoRestar, detalleID)
	} else {
		_, err = tx.Exec("DELETE FROM orden_detalles WHERE id = ?", detalleID)
	}
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al actualizar la orden"})
		return
	}

	_, err = tx.Exec("UPDATE ordenes SET total = GREATEST(0, total - ?) WHERE id = ?", montoRestar, ordenID)
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al actualizar el total"})
		return
	}

	tx.Commit()

	c.JSON(http.StatusOK, gin.H{"mensaje": "Platillo descontado de la orden", "restado": aRestar})
}

func agregarProductoPersonalizado(c *gin.Context) {
	ordenID := c.Param("id")

	var req AgregarPersonalizadoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Faltan datos del platillo (nombre o precio)"})
		return
	}

	nombre := strings.TrimSpace(req.Nombre)
	if nombre == "" || req.Precio <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "El nombre y el precio deben ser válidos"})
		return
	}

	cantidad := req.Cantidad
	if cantidad <= 0 {
		cantidad = 1
	}

	subtotal := req.Precio * float64(cantidad)

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error de base de datos"})
		return
	}

	if status, msg := verificarOrdenAbierta(tx, ordenID); status != 0 {
		tx.Rollback()
		c.JSON(status, gin.H{"error": msg})
		return
	}

	activo := 0
	if req.GuardarMenu {
		activo = 1
	}

	var productoID int64
	// Buscar si ya existe un producto con el mismo nombre y precio exacto
	err = tx.QueryRow("SELECT id FROM productos WHERE LOWER(TRIM(nombre)) = LOWER(?) AND precio = ? LIMIT 1",
		nombre, req.Precio).Scan(&productoID)
	if err != nil {
		res, err := tx.Exec("INSERT INTO productos (nombre, precio, categoria, activo) VALUES (?, ?, 'Personalizados', ?)",
			nombre, req.Precio, activo)
		if err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo registrar el nuevo platillo"})
			return
		}
		productoID, _ = res.LastInsertId()
	} else if req.GuardarMenu {
		// Si se pidió guardar en menú pero estaba inactivo, activarlo
		tx.Exec("UPDATE productos SET activo = 1 WHERE id = ?", productoID)
	}

	// Registrar o actualizar en orden_detalles
	if err = registrarDetalleOrden(tx, ordenID, productoID, cantidad, req.Precio, subtotal, req.Notas); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo agregar a la cuenta"})
		return
	}

	_, err = tx.Exec("UPDATE ordenes SET total = total + ? WHERE id = ?", subtotal, ordenID)
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo actualizar el total de la orden"})
		return
	}

	if err = tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar la orden"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje":     "Platillo personalizado agregado con éxito",
		"producto_id": productoID,
		"nombre":      nombre,
		"cantidad":    cantidad,
		"subtotal":    subtotal,
	})
}

func actualizarNotaDetalle(c *gin.Context) {
	ordenIDStr := c.Param("id")
	ordenID, err := strconv.Atoi(ordenIDStr)
	if err != nil || ordenID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de orden inválido"})
		return
	}
	detalleID, err := strconv.Atoi(c.Param("detalle_id"))
	if err != nil || detalleID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de detalle inválido"})
		return
	}

	var req ActualizarNotaDetalleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Formato de nota inválido"})
		return
	}
	nuevaNota := normalizarNota(req.Notas)

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	if status, msg := verificarOrdenAbierta(tx, ordenIDStr); status != 0 {
		tx.Rollback()
		c.JSON(status, gin.H{"error": msg})
		return
	}

	var productoID int64
	var cantidad int
	var subtotal float64
	err = tx.QueryRow("SELECT producto_id, cantidad, subtotal FROM orden_detalles WHERE id = ? AND orden_id = ? FOR UPDATE",
		detalleID, ordenID).Scan(&productoID, &cantidad, &subtotal)
	if err == sql.ErrNoRows {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"error": "El renglón no existe en la orden"})
		return
	}
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar el renglón"})
		return
	}

	var destinoID int
	err = tx.QueryRow("SELECT id FROM orden_detalles WHERE orden_id = ? AND producto_id = ? AND COALESCE(notas, '') = ? AND id != ? LIMIT 1 FOR UPDATE",
		ordenID, productoID, nuevaNota, detalleID).Scan(&destinoID)
	switch {
	case err == nil:
		if _, err := tx.Exec("UPDATE orden_detalles SET cantidad = cantidad + ?, subtotal = subtotal + ? WHERE id = ?",
			cantidad, subtotal, destinoID); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo fusionar la nota del platillo"})
			return
		}
		if _, err := tx.Exec("DELETE FROM orden_detalles WHERE id = ?", detalleID); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo actualizar el renglón"})
			return
		}
	case err == sql.ErrNoRows:
		if _, err := tx.Exec("UPDATE orden_detalles SET notas = ? WHERE id = ?", nuevaNota, detalleID); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar la nota"})
			return
		}
	default:
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al verificar duplicados de nota"})
		return
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar la nota"})
		return
	}

	resp := gin.H{
		"mensaje": "Nota actualizada",
		"notas":   nuevaNota,
	}
	if ordenActualizada, err := cargarOrden(ordenID); err == nil {
		resp["orden"] = ordenActualizada
	}
	c.JSON(http.StatusOK, resp)
}

func cancelarOrden(c *gin.Context) {
	ordenID, err := strconv.Atoi(c.Param("id"))
	if err != nil || ordenID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de orden inválido"})
		return
	}

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	var mesaID sql.NullInt64
	var estado, tipo string
	err = tx.QueryRow("SELECT mesa_id, estado, COALESCE(tipo, 'Comedor') FROM ordenes WHERE id = ? FOR UPDATE", ordenID).Scan(&mesaID, &estado, &tipo)
	if err == sql.ErrNoRows {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"error": "La orden no existe"})
		return
	}
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al consultar la orden"})
		return
	}
	if strings.EqualFold(tipo, "Evento") {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "Los eventos se cancelan desde el apartado de Eventos"})
		return
	}
	if estado == "Pagada" {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "No se puede cancelar una orden que ya fue pagada"})
		return
	}
	if estado == "Cancelada" {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "La orden ya fue cancelada"})
		return
	}

	if _, err := tx.Exec("UPDATE ordenes SET estado = 'Cancelada' WHERE id = ?", ordenID); err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo cancelar la orden"})
		return
	}

	mesaLiberada := false
	if mesaID.Valid {
		var otrasAbiertas int
		if err := tx.QueryRow("SELECT COUNT(*) FROM ordenes WHERE mesa_id = ? AND id != ? AND estado NOT IN ('Pagada', 'Cancelada')",
			mesaID.Int64, ordenID).Scan(&otrasAbiertas); err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al verificar el estado de la mesa"})
			return
		}
		if otrasAbiertas == 0 {
			if _, err := tx.Exec("UPDATE mesas SET estado = 'Libre' WHERE id = ?", mesaID.Int64); err != nil {
				tx.Rollback()
				c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo liberar la mesa"})
				return
			}
			mesaLiberada = true
		}
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo confirmar la cancelación"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje":       "Pedido cancelado exitosamente",
		"orden_id":      ordenID,
		"tipo":          tipo,
		"mesa_liberada": mesaLiberada,
	})
}

func getOrdenAbierta(c *gin.Context) {
	var ordenID int
	err := db.QueryRow("SELECT id FROM ordenes WHERE mesa_id = ? AND estado NOT IN ('Pagada', 'Cancelada') ORDER BY id DESC LIMIT 1", c.Param("id")).Scan(&ordenID)
	if err != nil {
		c.JSON(http.StatusOK, OrdenResponse{OrdenID: 0, Estado: "", Items: []ItemOrden{}})
		return
	}
	o, err := cargarOrden(ordenID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al cargar la orden"})
		return
	}
	c.JSON(http.StatusOK, o)
}

func getOrden(c *gin.Context) {
	var id int
	if _, err := fmt.Sscanf(c.Param("id"), "%d", &id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}
	o, err := cargarOrden(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "La orden no existe"})
		return
	}
	c.JSON(http.StatusOK, o)
}

func cargarOrden(ordenID int) (OrdenResponse, error) {
	o := OrdenResponse{OrdenID: ordenID, Items: []ItemOrden{}}
	var mesaID sql.NullInt64
	var numeroMesa sql.NullInt64
	var clienteNombre sql.NullString
	var tipo sql.NullString
	err := db.QueryRow(`
		SELECT o.estado, o.total, o.mesa_id, m.numero_mesa, o.cliente_nombre, o.tipo, COALESCE(o.es_prueba, 0)
		FROM ordenes o
		LEFT JOIN mesas m ON o.mesa_id = m.id
		WHERE o.id = ?`, ordenID).Scan(&o.Estado, &o.Total, &mesaID, &numeroMesa, &clienteNombre, &tipo, &o.EsPrueba)
	if err != nil {
		return o, err
	}
	if mesaID.Valid {
		o.MesaID = int(mesaID.Int64)
	}
	if numeroMesa.Valid {
		o.NumeroMesa = int(numeroMesa.Int64)
	}
	if clienteNombre.Valid {
		o.ClienteNombre = clienteNombre.String
	}
	if tipo.Valid && tipo.String != "" {
		o.Tipo = tipo.String
	} else {
		o.Tipo = "Comedor"
	}

	rows, err := db.Query(`SELECT MIN(od.id), p.id, p.nombre, COALESCE(p.categoria, ''), COALESCE(od.notas, ''), SUM(od.cantidad), SUM(od.subtotal)
		FROM orden_detalles od JOIN productos p ON od.producto_id = p.id
		WHERE od.orden_id = ?
		GROUP BY p.id, p.nombre, p.categoria, COALESCE(od.notas, '') ORDER BY MIN(od.id)`, ordenID)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	for rows.Next() {
		var it ItemOrden
		if rows.Scan(&it.DetalleID, &it.ProductoID, &it.Nombre, &it.Categoria, &it.Notas, &it.Cantidad, &it.Subtotal) == nil {
			o.Items = append(o.Items, it)
		}
	}
	ordenarItemsOrden(o.Items)
	return o, nil
}

func pagarOrden(c *gin.Context) {
	ordenID := c.Param("id")

	var req PagarOrdenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		req.MetodoPago = "Efectivo"
		req.Imprimir = true
	}

	var mesaID sql.NullInt64
	var subtotal float64
	var estado, tipo string
	var esPrueba bool
	if err := db.QueryRow("SELECT mesa_id, total, estado, COALESCE(tipo, 'Comedor'), COALESCE(es_prueba, 0) FROM ordenes WHERE id = ?", ordenID).Scan(&mesaID, &subtotal, &estado, &tipo, &esPrueba); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "La orden no existe"})
		return
	}
	if strings.EqualFold(tipo, "Evento") {
		c.JSON(http.StatusConflict, gin.H{"error": "Los eventos se liquidan desde el apartado de Eventos"})
		return
	}
	if estado == "Pagada" {
		c.JSON(http.StatusConflict, gin.H{"error": "La orden ya fue pagada"})
		return
	}
	if estado == "Cancelada" {
		c.JSON(http.StatusConflict, gin.H{"error": "No se puede cobrar una orden cancelada"})
		return
	}

	// Modelo de precios según el perfil de menú vigente:
	// - Tarjeta: cobra el precio exacto del menú más propina opcional.
	// - Efectivo: aplica 4% de descuento floor solo cuando está activo el menú nuevo.
	// - Mixto: la parte de tarjeta conserva precio de menú (+ propina) y el resto en efectivo sigue la regla vigente.
	comision := 0.0
	cfgMenu := obtenerConfigMenu(db)
	cobro, err := calcularCobroOrdenConDescuento(subtotal, req.MetodoPago, req.Propina, req.MontoTarjeta, cfgMenu.DescuentoEfectivoActivo)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Si hay cobro con tarjeta real (Tarjeta o Mixto): primero se cobra en la terminal y se espera la aprobación.
	// En órdenes de prueba se omite el cobro real en Point Smart.
	if cobro.PagoTarjeta > 0 && !esPrueba {
		if err := cobrarEnTerminal(ordenID, cobro.PagoTarjeta); err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
	}

	tx, err := db.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno"})
		return
	}

	if status, msg := verificarOrdenAbierta(tx, ordenID); status != 0 {
		tx.Rollback()
		c.JSON(status, gin.H{"error": msg})
		return
	}
	if _, err = tx.Exec("UPDATE ordenes SET estado = 'Pagada', fecha_pago = NOW(), metodo_pago = ?, comision = ?, propina = ?, total = ?, pago_efectivo = ?, pago_tarjeta = ?, pago_transferencia = ? WHERE id = ?",
		cobro.MetodoPago, comision, cobro.Propina, cobro.TotalFinal, cobro.PagoEfectivo, cobro.PagoTarjeta, cobro.PagoTransferencia, ordenID); err == nil {
		if mesaID.Valid {
			_, err = tx.Exec("UPDATE mesas SET estado = 'Libre' WHERE id = ?", mesaID.Int64)
		}
	}
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo cobrar la cuenta"})
		return
	}
	tx.Commit()

	var ticketErr string
	// Imprime el ticket térmico (con tarjeta, solo llega aquí si el pago fue aprobado)
	if req.Imprimir {
		if err := procesarImpresion(ordenID, cobro.MetodoPago, cobro.TotalFinal, cobro.Propina, cobro.PagoEfectivo, cobro.PagoTarjeta); err != nil {
			ticketErr = err.Error()
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje":       "Cuenta cobrada y mesa liberada",
		"metodo_pago":   cobro.MetodoPago,
		"subtotal":      subtotal,
		"descuento":     cobro.DescuentoEfectivo,
		"comision":      comision,
		"propina":       cobro.Propina,
		"pago_efectivo": cobro.PagoEfectivo,
		"pago_tarjeta":  cobro.PagoTarjeta,
		"total":         cobro.TotalFinal,
		"es_prueba":     esPrueba,
		"ticket_error":  ticketErr,
	})
}

func imprimirTicket(c *gin.Context) {
	ordenID := c.Param("id")
	var total, propina, pagoEfectivo, pagoTarjeta float64
	var metodoPago sql.NullString
	err := db.QueryRow("SELECT total, metodo_pago, COALESCE(propina, 0.0), COALESCE(pago_efectivo, 0.0), COALESCE(pago_tarjeta, 0.0) FROM ordenes WHERE id = ?", ordenID).Scan(&total, &metodoPago, &propina, &pagoEfectivo, &pagoTarjeta)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "La orden no existe"})
		return
	}

	metodo := ""
	if metodoPago.Valid {
		metodo = metodoPago.String
	}
	if err := procesarImpresion(ordenID, metodo, total, propina, pagoEfectivo, pagoTarjeta); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mensaje": "¡Ticket enviado a la terminal exitosamente!",
		"total":   total,
	})
}

type ordenMP struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	StatusDetail string `json:"status_detail"`
	Errors       []struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
}

// cobrarEnTerminal crea la orden de cobro en la Point Smart y espera hasta que
// el cliente pague. Devuelve nil solo si el pago fue aprobado (status "processed").
func cobrarEnTerminal(ordenID string, totalFinal float64) error {
	accessToken := os.Getenv("MP_ACCESS_TOKEN")
	deviceID := os.Getenv("MP_TERMINAL_ID")
	if accessToken == "" || deviceID == "" {
		return fmt.Errorf("faltan credenciales de Mercado Pago en variables de entorno")
	}

	payload := map[string]interface{}{
		"type":               "point",
		"external_reference": fmt.Sprintf("orden-%s-%d", ordenID, time.Now().Unix()),
		"description":        "Mariscos El Rinconcito",
		"transactions": map[string]interface{}{
			"payments": []map[string]interface{}{
				{"amount": fmt.Sprintf("%.2f", totalFinal)},
			},
		},
		"config": map[string]interface{}{
			"point": map[string]interface{}{
				"terminal_id":       deviceID,
				"print_on_terminal": "seller_ticket",
			},
		},
	}
	jsonData, _ := json.Marshal(payload)

	req, _ := http.NewRequest("POST", "https://api.mercadopago.com/v1/orders", bytes.NewBuffer(jsonData))
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Idempotency-Key", fmt.Sprintf("pay-orden-%s-%d", ordenID, time.Now().UnixNano()))

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("no se pudo contactar a Mercado Pago: %v", err)
	}
	var creada ordenMP
	json.NewDecoder(resp.Body).Decode(&creada)
	resp.Body.Close()

	if resp.StatusCode >= 400 || creada.ID == "" {
		if len(creada.Errors) > 0 && creada.Errors[0].Code == "already_queued_order_on_terminal" {
			return fmt.Errorf("la terminal tiene otro cobro pendiente; cancélalo en la pantalla de la terminal e intenta de nuevo")
		}
		return fmt.Errorf("Mercado Pago rechazó el cobro en terminal (status %d)", resp.StatusCode)
	}

	// Espera a que el cliente pague (máx. 90 s; Render/Cloudflare cortan a ~100 s)
	limite := time.Now().Add(90 * time.Second)
	for time.Now().Before(limite) {
		time.Sleep(2 * time.Second)

		greq, _ := http.NewRequest("GET", "https://api.mercadopago.com/v1/orders/"+creada.ID, nil)
		greq.Header.Set("Authorization", "Bearer "+accessToken)
		gresp, gerr := client.Do(greq)
		if gerr != nil {
			continue
		}
		var o ordenMP
		json.NewDecoder(gresp.Body).Decode(&o)
		gresp.Body.Close()

		switch o.Status {
		case "processed":
			return nil
		case "failed":
			return fmt.Errorf("el pago con tarjeta fue rechazado")
		case "canceled":
			return fmt.Errorf("el cobro fue cancelado en la terminal")
		case "expired":
			return fmt.Errorf("el cobro en la terminal expiró")
		}
	}

	// Tiempo agotado: cancelar para no dejar la terminal bloqueada
	creq, _ := http.NewRequest("POST", "https://api.mercadopago.com/v1/orders/"+creada.ID+"/cancel", nil)
	creq.Header.Set("Authorization", "Bearer "+accessToken)
	creq.Header.Set("X-Idempotency-Key", fmt.Sprintf("cancel-%s-%d", creada.ID, time.Now().UnixNano()))
	creq.Header.Set("x-allow-cancelable-status", "at_terminal")
	if cresp, cerr := client.Do(creq); cerr == nil {
		cresp.Body.Close()
	}
	return fmt.Errorf("tiempo agotado esperando el pago con tarjeta; el cobro fue cancelado")
}

func cargarDatosTicketOrden(ordenID string) (mesa int, tipoStr string, cli string, lineas []LineaTicket, totalCalculado float64, err error) {
	var mesaNum sql.NullInt64
	var clienteNombre sql.NullString
	var tipo sql.NullString
	err = db.QueryRow(`
		SELECT m.numero_mesa, o.cliente_nombre, o.tipo
		FROM ordenes o LEFT JOIN mesas m ON o.mesa_id = m.id WHERE o.id = ?`, ordenID).Scan(&mesaNum, &clienteNombre, &tipo)
	if err != nil {
		return 0, "", "", nil, 0, err
	}

	if mesaNum.Valid {
		mesa = int(mesaNum.Int64)
	}
	if clienteNombre.Valid {
		cli = clienteNombre.String
	}
	tipoStr = "Comedor"
	if tipo.Valid && tipo.String != "" {
		tipoStr = tipo.String
	}

	rows, err := db.Query(`
		SELECT p.nombre, COALESCE(p.categoria, ''), COALESCE(od.notas, ''), od.precio_unitario, SUM(od.cantidad)
		FROM orden_detalles od
		JOIN productos p ON od.producto_id = p.id
		WHERE od.orden_id = ?
		GROUP BY p.id, p.nombre, p.categoria, COALESCE(od.notas, ''), od.precio_unitario ORDER BY MIN(od.id)`, ordenID)
	if err != nil {
		return 0, "", "", nil, 0, err
	}
	defer rows.Close()

	for rows.Next() {
		var l LineaTicket
		var precioUnit float64
		if rows.Scan(&l.Nombre, &l.Categoria, &l.Notas, &precioUnit, &l.Cantidad) == nil {
			l.Subtotal = precioUnit * float64(l.Cantidad)
			totalCalculado += l.Subtotal
			lineas = append(lineas, l)
		}
	}
	return mesa, tipoStr, cli, lineas, totalCalculado, nil
}

func enviarImpresionPoint(referencia string, ticketText string) error {
	accessToken := os.Getenv("MP_ACCESS_TOKEN")
	deviceID := os.Getenv("MP_TERMINAL_ID")
	if accessToken == "" || deviceID == "" {
		return fmt.Errorf("faltan credenciales de Mercado Pago en variables de entorno")
	}

	idempotencyKey := fmt.Sprintf("print-%s-%d", referencia, time.Now().UnixNano())
	payload := map[string]interface{}{
		"type":               "print",
		"external_reference": idempotencyKey,
		"config": map[string]interface{}{
			"point": map[string]interface{}{
				"terminal_id": deviceID,
				"subtype":     "custom",
			},
		},
		"content": ticketText,
	}
	jsonData, _ := json.Marshal(payload)

	req, _ := http.NewRequest("POST", "https://api.mercadopago.com/terminals/v1/actions", bytes.NewBuffer(jsonData))
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Idempotency-Key", idempotencyKey)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, clientErr := client.Do(req)
	if clientErr != nil {
		return clientErr
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("Mercado Pago rechazó la impresión (status %d)", resp.StatusCode)
	}
	return nil
}

func procesarImpresion(ordenID string, metodoPago string, total float64, propina float64, pagoEfectivo float64, pagoTarjeta float64) error {
	mesa, tipoStr, cli, lineas, totalCalculado, err := cargarDatosTicketOrden(ordenID)
	if err != nil {
		return err
	}

	efec, tarj := resolverMontosPagoOrden(metodoPago, total, pagoEfectivo, pagoTarjeta)
	descuento := 0.0
	if strings.EqualFold(metodoPago, "Tarjeta") {
		if total <= 0 {
			total = totalCalculado + propina
			tarj = total
			efec = 0
		}
	} else {
		if total <= 0 {
			total, descuento = calcularTotalCobroConDescuento(totalCalculado, metodoPago, 0, obtenerConfigMenu(db).DescuentoEfectivoActivo)
			efec = total
			tarj = 0
		} else if totalCalculado+propina > total {
			descuento = redondearCentavos(totalCalculado + propina - total)
		}
	}

	ticketText := formatearTicketConDesglose(ordenID, mesa, tipoStr, cli, lineas, metodoPago, total, propina, descuento, efec, tarj, time.Now().In(zonaMexico()))
	return enviarImpresionPoint("orden-"+ordenID, ticketText)
}
