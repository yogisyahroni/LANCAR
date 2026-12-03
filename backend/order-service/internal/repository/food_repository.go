package repository

import (
	"database/sql"
	"tembus/order-service/internal/domain"
)

// foodRepo — implementasi domain.FoodRepository (FOOD-BIKE-072/073/074).
// Order-service butuh: baca merchant, baca menu items, dan tulis
// order + food_order_items dalam SATU transaksi.
// Composition ke *postgresRepo supaya bisa pakai insertOrder helper.
type foodRepo struct {
	*postgresRepo
}

func NewFoodRepository(db, readDB *sql.DB, configRepo domain.ConfigRepository) domain.FoodRepository {
	return &foodRepo{
		postgresRepo: &postgresRepo{db: db, readDB: readDB, configRepo: configRepo},
	}
}
