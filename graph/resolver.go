package graph

import (
	"database/sql"
	"sync"

	"example.com/go-todo/graph/model"
	"github.com/alexedwards/scs/v2"
	"gorm.io/gorm"
)

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require here.

type Resolver struct {
	Todos   []*model.Todo
	mu      sync.Mutex
	DB      *sql.DB
	Gorm    *gorm.DB
	Users   []*model.User
	Session *scs.SessionManager
}
