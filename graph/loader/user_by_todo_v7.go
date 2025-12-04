package loader

import (
	"context"
	"net/http"
	"time"

	dl "github.com/graph-gophers/dataloader/v7"
	"gorm.io/gorm"

	"example.com/go-todo/dbmodel"
)

type ctxKey string

const userByTodoKey ctxKey = "userByTodoIDLoader"

// ==== Public API =============================================================

// Middleware: 1リクエストごとに v7 Loader を作って Context に注入
func Middleware(db *gorm.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ul := newUserByTodoLoader(db)
		ctx := context.WithValue(r.Context(), userByTodoKey, ul)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// UserByTodoFrom: 既存の呼び出し名を維持（戻り値型のみ v7 に）
func UserByTodoFrom(ctx context.Context) *dl.Loader[int, *dbmodel.User] {
	if v, ok := ctx.Value(userByTodoKey).(*dl.Loader[int, *dbmodel.User]); ok {
		return v
	}
	return nil
}

// ==== Internal: v7 Loader 実装 ===============================================

func newUserByTodoLoader(db *gorm.DB) *dl.Loader[int, *dbmodel.User] {
	// K,V を固定した BatchFunc。keys の順番で []*Result を返すのが約束
	var batchFn dl.BatchFunc[int, *dbmodel.User] = func(ctx context.Context, keys []int) []*dl.Result[*dbmodel.User] {
		rows, err := queryUsersByTodoIDs(db, keys)
		if err != nil {
			out := make([]*dl.Result[*dbmodel.User], len(keys))
			for i := range out {
				out[i] = &dl.Result[*dbmodel.User]{Error: err}
			}
			return out
		}

		// todo_id -> *User へ集約
		byTodo := make(map[int]*dbmodel.User, len(rows))
		for _, r := range rows {
			u := dbmodel.User{ID: r.ID, Name: r.Name}
			byTodo[r.TodoID] = &u
		}

		// keys の順番に合わせて返す（見つからないキーは Data:nil）
		out := make([]*dl.Result[*dbmodel.User], len(keys))
		for i, k := range keys {
			out[i] = &dl.Result[*dbmodel.User]{Data: byTodo[k]}
		}
		return out
	}

	// ★ オプションはジェネリクスを必ず明示して“呼び出す”
	opts := []dl.Option[int, *dbmodel.User]{
		dl.WithWait[int, *dbmodel.User](2 * time.Millisecond),
		dl.WithBatchCapacity[int, *dbmodel.User](100),
	}

	return dl.NewBatchedLoader[int, *dbmodel.User](batchFn, opts...)
}

// ==== DB access（IN で一括取得して結合） ======================================

type userJoinRow struct {
	TodoID int
	ID     string
	Name   string
}

func queryUsersByTodoIDs(db *gorm.DB, keys []int) ([]userJoinRow, error) {
	var rows []userJoinRow
	err := db.
		Table("todos").
		Select("todos.id AS todo_id, users.id, users.name").
		Joins("JOIN users ON users.id = todos.user_id").
		Where("todos.id IN ?", keys).
		Scan(&rows).Error
	return rows, err
}
