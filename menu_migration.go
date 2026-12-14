package main

import (
	"database/sql"
	"log"
)

type platilloCatalogo struct {
	Nombre    string
	Precio    float64
	Categoria string
}

// aplicarMigracionMenuEditorial2026 actualiza una sola vez el catálogo al Menú Editorial
// (precios para tarjeta, conserva Filete Empapelado y desactiva Chiles Rellenos / Cerveza).
func aplicarMigracionMenuEditorial2026(database *sql.DB) {
	const claveMigracion = "menu_editorial_2026_12"

	if _, err := database.Exec(`
		CREATE TABLE IF NOT EXISTS migraciones_aplicadas (
			clave VARCHAR(64) PRIMARY KEY,
			aplicada_en DATETIME DEFAULT CURRENT_TIMESTAMP
		)`); err != nil {
		log.Printf("Aviso: no se pudo crear tabla migraciones_aplicadas: %v", err)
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

	platillos := []platilloCatalogo{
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

	desactivar := []string{
		"Chile Relleno Camarón y Pulpo",
		"Chile Relleno de Camarón",
		"Chile Relleno de Mariscos",
		"Cerveza",
	}

	tx, err := database.Begin()
	if err != nil {
		log.Printf("Aviso: no se pudo iniciar migración %s: %v", claveMigracion, err)
		return
	}

	for _, p := range platillos {
		var id int
		err := tx.QueryRow("SELECT id FROM productos WHERE LOWER(TRIM(nombre)) = LOWER(?) LIMIT 1", p.Nombre).Scan(&id)
		if err == sql.ErrNoRows {
			if _, err = tx.Exec("INSERT INTO productos (nombre, precio, categoria, activo) VALUES (?, ?, ?, 1)", p.Nombre, p.Precio, p.Categoria); err != nil {
				tx.Rollback()
				log.Printf("Aviso: error insertando %s en migración %s: %v", p.Nombre, claveMigracion, err)
				return
			}
			continue
		}
		if err != nil {
			tx.Rollback()
			log.Printf("Aviso: error consultando %s en migración %s: %v", p.Nombre, claveMigracion, err)
			return
		}
		if _, err = tx.Exec("UPDATE productos SET precio = ?, categoria = ?, activo = 1 WHERE id = ?", p.Precio, p.Categoria, id); err != nil {
			tx.Rollback()
			log.Printf("Aviso: error actualizando %s en migración %s: %v", p.Nombre, claveMigracion, err)
			return
		}
	}

	for _, nombre := range desactivar {
		if _, err := tx.Exec("UPDATE productos SET activo = 0 WHERE LOWER(TRIM(nombre)) = LOWER(?)", nombre); err != nil {
			tx.Rollback()
			log.Printf("Aviso: error desactivando %s en migración %s: %v", nombre, claveMigracion, err)
			return
		}
	}

	if _, err := tx.Exec("INSERT INTO migraciones_aplicadas (clave) VALUES (?)", claveMigracion); err != nil {
		tx.Rollback()
		log.Printf("Aviso: no se pudo registrar migración %s: %v", claveMigracion, err)
		return
	}

	if err := tx.Commit(); err != nil {
		log.Printf("Aviso: error confirmando migración %s: %v", claveMigracion, err)
		return
	}
	log.Printf("Migración %s aplicada correctamente (%d platillos actualizados)", claveMigracion, len(platillos))
}
