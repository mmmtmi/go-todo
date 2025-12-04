// loader/todos_by_user_model.go
package loader

import (
	"context"
	"net/http"

	"time"

	dl "github.com/graph-gophers/dataloader/v7"
	"gorm.io/gorm"

	"example.com/go-todo/dbmodel"
	"example.com/go-todo/graph/model"
)

const todosByUserModelKey ctxKey = "todosByUserModelKey"

// userIDに紐づくTodoを読む
type todoReader struct {
	db *gorm.DB
}

// BatchFunc: keys([]string=userIDs) -> []*Result[[]*model.Todo]（keys順）
func (r *todoReader) getTodosByUserIDs(
	ctx context.Context,
	userIDs []string,
) []*dl.Result[[]*model.Todo] {
	// まとめて取得
	var dt []dbmodel.Todo
	if err := r.db.WithContext(ctx).
		Where("user_id IN ?", userIDs).
		Order("user_id ASC, id ASC").
		Find(&dt).Error; err != nil {
		// 失敗時は keys 長に合わせて同じエラーを返す
		res := make([]*dl.Result[[]*model.Todo], len(userIDs))
		for i := range res {
			res[i] = &dl.Result[[]*model.Todo]{Error: err}
		}
		return res
	}

	// userID -> []*model.Todo へバケツ分け
	bucket := make(map[string][]*model.Todo, len(userIDs))
	for _, t := range dt {
		bucket[t.UserID] = append(bucket[t.UserID], &model.Todo{
			ID:   t.ID,
			Text: t.Text,
			Done: t.Done,
			// NOTE: model.Todo に UserID が無い想定。Userは別リゾルバで解決。
		})
	}

	// keys順に結果スライスを作成
	res := make([]*dl.Result[[]*model.Todo], len(userIDs))
	for i, uid := range userIDs {
		todos := bucket[uid]
		if todos == nil {
			todos = []*model.Todo{} // 該当なしは空スライス
		}
		res[i] = &dl.Result[[]*model.Todo]{Data: todos}
	}
	return res
}

// ===== Loaders =====
type Loaders struct {
	// 1 userID -> []*model.Todo
	TodosByUserLoader *dl.Loader[string, []*model.Todo]
}

func NewLoaders(conn *gorm.DB) *Loaders {
	tr := &todoReader{db: conn}
	return &Loaders{
		TodosByUserLoader: dl.NewBatchedLoader(
			tr.getTodosByUserIDs,
			dl.WithWait[string, []*model.Todo](2*time.Millisecond),
			dl.WithBatchCapacity[string, []*model.Todo](100),
		),
	}
}

// ===== Middleware / Context =====
func MiddlewareTodo(conn *gorm.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		loader := NewLoaders(conn)
		r = r.WithContext(context.WithValue(r.Context(), todosByUserModelKey, loader))
		next.ServeHTTP(w, r)
	})
}

func For(ctx context.Context) *Loaders {
	return ctx.Value(todosByUserModelKey).(*Loaders)
}

// ===== Helper（Thunk対応）=====

// 単一ユーザー: thunk() は ([]*model.Todo, error)
func GetTodosByUser(ctx context.Context, userID string) ([]*model.Todo, error) {
	thunk := For(ctx).TodosByUserLoader.Load(ctx, userID)
	return thunk()
}

// 複数ユーザー: thunk() は ([][]*model.Todo, []error)
func GetTodosByUsers(ctx context.Context, userIDs []string) ([][]*model.Todo, []error) {
	thunk := For(ctx).TodosByUserLoader.LoadMany(ctx, userIDs)
	return thunk()
}
