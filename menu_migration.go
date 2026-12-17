package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	PerfilMenuAnterior  = "anterior"
	PerfilMenuEditorial = "editorial"
)

type platilloCatalogo struct {
	Nombre    string
	Precio    float64
	Categoria string
}

type ConfigMenuResponse struct {
	PerfilMenu              string `json:"perfil_menu"`
	NombreMenu              string `json:"nombre_menu"`
	DescuentoEfectivoActivo bool   `json:"descuento_efectivo_activo"`
}

type CambiarPerfilMenuRequest struct {
	Perfil string `json:"perfil" binding:"required"`
}

func platillosDesactivadosMenu() []string {
	return []string{
		"Chile Relleno Camarón y Pulpo",
		"Chile Relleno de Camarón",
		"Chile Relleno de Mariscos",
		"Cerveza",
	}
}

func platillosMenuEditorial() []platilloCatalogo {
	return []platilloCatalogo{
		{"Piña Rellena de Mariscos", 235.00, "Especialidades"},
		{"Plátano Relleno de Mariscos", 235.00, "Especialidades"},
		{"Cazuela Jarocha", 205.00, "Especialidades"},
		{"Arroz a la Tumbada", 230.00, "Especialidades"},
		{"Mixiote de Mariscos", 195.00, "Especialidades"},
		{"Alambre de Mariscos", 195.00, "Especialidades"},
		{"Aguachile de Camarón", 200.00, "Especialidades"},

		{"Camarones Empanizados", 220.00, "Camarones"},
		{"Camarones Al Mojo de Ajo", 220.00, "Camarones"},
		{"Camarones Al Ajillo", 220.00, "Camarones"},
		{"Camarones A la Diabla", 220.00, "Camarones"},
		{"Camarones Al Chipotle", 220.00, "Camarones"},
		{"Camarones Al Coco", 220.00, "Camarones"},

		{"Filete Chicharrón de Pescado", 175.00, "Filetes"},
		{"Filete Empanizado", 160.00, "Filetes"},
		{"Filete A la Parmesana", 175.00, "Filetes"},
		{"Filete A la Diabla", 175.00, "Filetes"},
		{"Filete A la Plancha", 160.00, "Filetes"},
		{"Filete Relleno de Mariscos", 235.00, "Filetes"},
		{"Filete Empapelado", 175.00, "Filetes"},

		{"Empanada de Atún", 55.00, "Empanadas"},
		{"Empanada de Camarón", 65.00, "Empanadas"},
		{"Empanada de Camarón con Pulpo", 70.00, "Empanadas"},

		{"Orden Pescadillas (2)", 65.00, "Quesadillas"},

		{"Coctel Camarón Chico", 110.00, "Cocteles"},
		{"Coctel Pulpo Chico", 110.00, "Cocteles"},
		{"Coctel Campechano Chico", 110.00, "Cocteles"},
		{"Coctel Camarón Grande", 200.00, "Cocteles"},
		{"Coctel Pulpo Grande", 200.00, "Cocteles"},
		{"Coctel Campechano Grande", 200.00, "Cocteles"},
		{"Coctel Camarón En bola", 255.00, "Cocteles"},
		{"Coctel Campechano En bola", 255.00, "Cocteles"},

		{"Caldo de Camarón Pelado", 200.00, "Caldos"},
		{"Caldo de Camarón, Pescado", 185.00, "Caldos"},
		{"Sopa de Mariscos", 200.00, "Caldos"},
		{"Caldo de Camarón (para pelar)", 170.00, "Caldos"},
		{"Caldo de Pescado", 160.00, "Caldos"},

		{"Mojarra Frita", 190.00, "Mojarras"},
		{"Mojarra Al mojo de Ajo", 190.00, "Mojarras"},
		{"Mojarra A la Diabla", 190.00, "Mojarras"},
		{"Mojarra Empapelada", 190.00, "Mojarras"},

		{"Orden de Arroz", 65.00, "Órdenes Extra"},
		{"Orden de Arroz con Queso", 80.00, "Órdenes Extra"},
		{"Orden de Arroz con Camarones", 125.00, "Órdenes Extra"},
		{"Orden de Ensalada", 65.00, "Órdenes Extra"},

		{"Plátanos con Crema", 55.00, "Postres"},
		{"Duraznos con Rompope", 55.00, "Postres"},
		{"Ate con Queso", 55.00, "Postres"},

		{"Refresco 355 ml", 35.00, "Bebidas"},
		{"Refresco 600 ml", 45.00, "Bebidas"},
		{"Agua 500 ml", 30.00, "Bebidas"},
	}
}

func platillosMenuAnterior() []platilloCatalogo {
	return []platilloCatalogo{
		{"Piña Rellena de Mariscos", 185.00, "Especialidades"},
		{"Plátano Relleno de Mariscos", 185.00, "Especialidades"},
		{"Cazuela Jarocha", 150.00, "Especialidades"},
		{"Arroz a la Tumbada", 180.00, "Especialidades"},
		{"Mixiote de Mariscos", 150.00, "Especialidades"},
		{"Alambre de Mariscos", 150.00, "Especialidades"},
		{"Aguachile de Camarón", 185.00, "Especialidades"},

		{"Camarones Empanizados", 170.00, "Camarones"},
		{"Camarones Al Mojo de Ajo", 170.00, "Camarones"},
		{"Camarones Al Ajillo", 170.00, "Camarones"},
		{"Camarones A la Diabla", 170.00, "Camarones"},
		{"Camarones Al Chipotle", 170.00, "Camarones"},
		{"Camarones Al Coco", 170.00, "Camarones"},

		{"Filete Chicharrón de Pescado", 160.00, "Filetes"},
		{"Filete Empanizado", 130.00, "Filetes"},
		{"Filete A la Parmesana", 140.00, "Filetes"},
		{"Filete A la Diabla", 140.00, "Filetes"},
		{"Filete A la Plancha", 130.00, "Filetes"},
		{"Filete Relleno de Mariscos", 185.00, "Filetes"},
		{"Filete Empapelado", 140.00, "Filetes"},

		{"Empanada de Atún", 40.00, "Empanadas"},
		{"Empanada de Camarón", 50.00, "Empanadas"},
		{"Empanada de Camarón con Pulpo", 60.00, "Empanadas"},

		{"Orden Pescadillas (2)", 50.00, "Quesadillas"},

		{"Coctel Camarón Chico", 90.00, "Cocteles"},
		{"Coctel Pulpo Chico", 90.00, "Cocteles"},
		{"Coctel Campechano Chico", 90.00, "Cocteles"},
		{"Coctel Camarón Grande", 165.00, "Cocteles"},
		{"Coctel Pulpo Grande", 165.00, "Cocteles"},
		{"Coctel Campechano Grande", 165.00, "Cocteles"},
		{"Coctel Camarón En bola", 200.00, "Cocteles"},
		{"Coctel Campechano En bola", 200.00, "Cocteles"},

		{"Caldo de Camarón Pelado", 165.00, "Caldos"},
		{"Caldo de Camarón, Pescado", 140.00, "Caldos"},
		{"Sopa de Mariscos", 165.00, "Caldos"},
		{"Caldo de Camarón (para pelar)", 140.00, "Caldos"},
		{"Caldo de Pescado", 130.00, "Caldos"},

		{"Mojarra Frita", 150.00, "Mojarras"},
		{"Mojarra Al mojo de Ajo", 150.00, "Mojarras"},
		{"Mojarra A la Diabla", 150.00, "Mojarras"},
		{"Mojarra Empapelada", 150.00, "Mojarras"},

		{"Orden de Arroz", 50.00, "Órdenes Extra"},
		{"Orden de Arroz con Queso", 55.00, "Órdenes Extra"},
		{"Orden de Arroz con Camarones", 90.00, "Órdenes Extra"},
		{"Orden de Ensalada", 40.00, "Órdenes Extra"},

		{"Plátanos con Crema", 50.00, "Postres"},
		{"Duraznos con Rompope", 50.00, "Postres"},
		{"Ate con Queso", 50.00, "Postres"},

		{"Refresco 355 ml", 30.00, "Bebidas"},
		{"Refresco 600 ml", 35.00, "Bebidas"},
		{"Agua 500 ml", 30.00, "Bebidas"},
	}
}

func configMenuParaPerfil(perfil string) ConfigMenuResponse {
	if strings.EqualFold(strings.TrimSpace(perfil), PerfilMenuAnterior) {
		return ConfigMenuResponse{
			PerfilMenu:              PerfilMenuAnterior,
			NombreMenu:              "Menú Anterior (mismo precio Efectivo/Tarjeta)",
			DescuentoEfectivoActivo: false,
		}
	}
	return ConfigMenuResponse{
		PerfilMenu:              PerfilMenuEditorial,
		NombreMenu:              "Menú Nuevo Editorial (-4% en Efectivo)",
		DescuentoEfectivoActivo: true,
	}
}

func obtenerConfigMenu(database *sql.DB) ConfigMenuResponse {
	if database == nil {
		return configMenuParaPerfil(PerfilMenuEditorial)
	}
	var valor string
	err := database.QueryRow("SELECT valor FROM configuracion_sistema WHERE clave = 'perfil_menu' LIMIT 1").Scan(&valor)
	if err != nil {
		return configMenuParaPerfil(PerfilMenuEditorial)
	}
	return configMenuParaPerfil(valor)
}

func aplicarPerfilMenu(database *sql.DB, perfil string) (int, error) {
	if database == nil {
		return 0, fmt.Errorf("base de datos no disponible")
	}

	var platillos []platilloCatalogo
	var perfilNorm string
	switch strings.ToLower(strings.TrimSpace(perfil)) {
	case PerfilMenuAnterior:
		perfilNorm = PerfilMenuAnterior
		platillos = platillosMenuAnterior()
	case PerfilMenuEditorial:
		perfilNorm = PerfilMenuEditorial
		platillos = platillosMenuEditorial()
	default:
		return 0, fmt.Errorf("perfil de menú inválido (usa 'anterior' o 'editorial')")
	}

	tx, err := database.Begin()
	if err != nil {
		return 0, err
	}

	for _, p := range platillos {
		var id int
		err := tx.QueryRow("SELECT id FROM productos WHERE LOWER(TRIM(nombre)) = LOWER(?) LIMIT 1", p.Nombre).Scan(&id)
		if err == sql.ErrNoRows {
			if _, err = tx.Exec("INSERT INTO productos (nombre, precio, categoria, activo) VALUES (?, ?, ?, 1)", p.Nombre, p.Precio, p.Categoria); err != nil {
				tx.Rollback()
				return 0, err
			}
			continue
		}
		if err != nil {
			tx.Rollback()
			return 0, err
		}
		if _, err = tx.Exec("UPDATE productos SET precio = ?, categoria = ?, activo = 1 WHERE id = ?", p.Precio, p.Categoria, id); err != nil {
			tx.Rollback()
			return 0, err
		}
	}

	for _, nombre := range platillosDesactivadosMenu() {
		if _, err := tx.Exec("UPDATE productos SET activo = 0 WHERE LOWER(TRIM(nombre)) = LOWER(?)", nombre); err != nil {
			tx.Rollback()
			return 0, err
		}
	}

	if _, err := tx.Exec("INSERT INTO configuracion_sistema (clave, valor) VALUES ('perfil_menu', ?) ON DUPLICATE KEY UPDATE valor = VALUES(valor)", perfilNorm); err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(platillos), nil
}

// inicializarPerfilMenu crea la tabla de configuración y activa una sola vez el perfil Menú Anterior
// conservando desactivados los platillos retirados del nuevo menú.
func inicializarPerfilMenu(database *sql.DB) {
	const claveMigracion = "perfil_menu_anterior_2026_12"

	if _, err := database.Exec(`
		CREATE TABLE IF NOT EXISTS migraciones_aplicadas (
			clave VARCHAR(64) PRIMARY KEY,
			aplicada_en DATETIME DEFAULT CURRENT_TIMESTAMP
		)`); err != nil {
		log.Printf("Aviso: no se pudo crear tabla migraciones_aplicadas: %v", err)
		return
	}

	if _, err := database.Exec(`
		CREATE TABLE IF NOT EXISTS configuracion_sistema (
			clave VARCHAR(64) PRIMARY KEY,
			valor VARCHAR(120) NOT NULL,
			actualizado_en DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		)`); err != nil {
		log.Printf("Aviso: no se pudo crear tabla configuracion_sistema: %v", err)
		return
	}

	var yaAplicada int
	if err := database.QueryRow("SELECT COUNT(*) FROM migraciones_aplicadas WHERE clave = ?", claveMigracion).Scan(&yaAplicada); err != nil {
		log.Printf("Aviso: no se pudo verificar migración %s: %v", claveMigracion, err)
		return
	}
	if yaAplicada > 0 {
		return
	}

	actualizados, err := aplicarPerfilMenu(database, PerfilMenuAnterior)
	if err != nil {
		log.Printf("Aviso: error aplicando perfil inicial %s: %v", PerfilMenuAnterior, err)
		return
	}

	if _, err := database.Exec("INSERT INTO migraciones_aplicadas (clave) VALUES (?)", claveMigracion); err != nil {
		log.Printf("Aviso: no se pudo registrar migración %s: %v", claveMigracion, err)
		return
	}

	log.Printf("Perfil inicial %s aplicado correctamente (%d platillos actualizados)", PerfilMenuAnterior, actualizados)
}

func getConfigMenu(c *gin.Context) {
	c.JSON(http.StatusOK, obtenerConfigMenu(db))
}

func adminCambiarPerfilMenu(c *gin.Context) {
	var req CambiarPerfilMenuRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Debes indicar el perfil de menú"})
		return
	}

	actualizados, err := aplicarPerfilMenu(db, req.Perfil)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "inválido") {
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	cfg := configMenuParaPerfil(req.Perfil)
	c.JSON(http.StatusOK, gin.H{
		"perfil_menu":               cfg.PerfilMenu,
		"nombre_menu":               cfg.NombreMenu,
		"descuento_efectivo_activo": cfg.DescuentoEfectivoActivo,
		"actualizados":              actualizados,
		"mensaje":                   fmt.Sprintf("%s activado (%d platillos actualizados)", cfg.NombreMenu, actualizados),
	})
}
