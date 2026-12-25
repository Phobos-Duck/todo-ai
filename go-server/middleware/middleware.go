package middleware

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"example.com/todo-ai/models"
	"github.com/gorilla/mux"
	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
)

var db *sql.DB

type contextKey string

const userIDKey contextKey = "userID"

// InitDB открывает SQLite, создаёт необходимые таблицы и выполняет миграции схемы.
// Возвращает ошибку, если база данных не может быть подготовлена.
func InitDB() error {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = filepath.Join("data", "tasks.db")
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return err
	}
	var err error
	db, err = sql.Open("sqlite3", dbPath)
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	schema := `CREATE TABLE IF NOT EXISTS users(id INTEGER PRIMARY KEY AUTOINCREMENT,name TEXT NOT NULL,email TEXT NOT NULL COLLATE NOCASE UNIQUE,password_hash TEXT NOT NULL,created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);
 CREATE TABLE IF NOT EXISTS tasks(id INTEGER PRIMARY KEY AUTOINCREMENT,text_task TEXT NOT NULL,comment TEXT NOT NULL DEFAULT '',worker_id INTEGER NOT NULL DEFAULT 0,time TEXT NOT NULL DEFAULT '',status INTEGER NOT NULL DEFAULT 0,user_id INTEGER NOT NULL DEFAULT 0);
 CREATE TABLE IF NOT EXISTS workers(id INTEGER PRIMARY KEY AUTOINCREMENT,name TEXT NOT NULL UNIQUE);
 CREATE TABLE IF NOT EXISTS sessions(token TEXT PRIMARY KEY,user_id INTEGER NOT NULL,expires_at TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS task_translations(task_id INTEGER NOT NULL,language TEXT NOT NULL,text_task TEXT NOT NULL,comment TEXT NOT NULL DEFAULT '',PRIMARY KEY(task_id,language));`
	if _, err = db.Exec(schema); err != nil {
		return err
	}
	for _, col := range []struct{ name, ddl string }{{"owner_id", "ALTER TABLE tasks ADD COLUMN owner_id INTEGER NOT NULL DEFAULT 0"}, {"source_language", "ALTER TABLE tasks ADD COLUMN source_language TEXT NOT NULL DEFAULT 'ru'"}} {
		if err = ensureColumn("tasks", col.name, col.ddl); err != nil {
			return err
		}
	}
	if err = seedUsersAndTasks(); err != nil {
		return err
	}
	// Assign legacy tasks that had no owner to the first account, so they remain accessible.
	var firstUserID int
	if err = db.QueryRow("SELECT id FROM users ORDER BY id LIMIT 1").Scan(&firstUserID); err != nil {
		return err
	}
	_, _ = db.Exec("UPDATE tasks SET owner_id=user_id WHERE owner_id=0 AND user_id>0")
	_, _ = db.Exec("UPDATE tasks SET owner_id=? WHERE owner_id=0", firstUserID)
	var count int
	if err = db.QueryRow("SELECT COUNT(*) FROM workers").Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		if _, err = db.Exec("INSERT INTO workers(name) VALUES(?)", "Без ответственного"); err != nil {
			return err
		}
	}
	return db.Ping()
}

func ensureColumn(table, column, ddl string) error {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var def interface{}
		if err := rows.Scan(&cid, &name, &typ, &notnull, &def, &pk); err != nil {
			return err
		}
		if name == column {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !found {
		_, err = db.Exec(ddl)
	}
	return err
}

func seedUsersAndTasks() error {
	demos := []struct{ name, email, password string }{{"Анна Смирнова", "anna@example.com", "demo12345"}, {"Иван Петров", "ivan@example.com", "demo12345"}}
	for _, d := range demos {
		var n int
		if err := db.QueryRow("SELECT COUNT(*) FROM users WHERE email=?", d.email).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			h, e := bcrypt.GenerateFromPassword([]byte(d.password), bcrypt.DefaultCost)
			if e != nil {
				return e
			}
			if _, e = db.Exec("INSERT INTO users(name,email,password_hash) VALUES(?,?,?)", d.name, d.email, string(h)); e != nil {
				return e
			}
		}
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM tasks").Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		var anna, ivan int
		if err := db.QueryRow("SELECT id FROM users WHERE email='anna@example.com'").Scan(&anna); err != nil {
			return err
		}
		if err := db.QueryRow("SELECT id FROM users WHERE email='ivan@example.com'").Scan(&ivan); err != nil {
			return err
		}
		now := time.Now()
		samples := []struct {
			title, comment              string
			owner, assigned, days, hour int
			done                        bool
		}{{"Подготовить план проекта", "Составить список основных этапов", anna, anna, 0, 17, false}, {"Проверить документацию", "Уточнить требования и оформить замечания", ivan, ivan, 1, 12, false}, {"Подготовить презентацию", "Собрать материалы для выступления", anna, anna, 2, 15, false}, {"Проверить выполненные задачи", "Подвести итоги работы", ivan, ivan, -1, 16, true}}
		for _, s := range samples {
			due := time.Date(now.Year(), now.Month(), now.Day()+s.days, s.hour, 0, 0, 0, now.Location())
			if _, err := db.Exec("INSERT INTO tasks(text_task,comment,time,status,user_id,owner_id,source_language) VALUES(?,?,?,?,?,?,?)", s.title, s.comment, due.Format("2006-01-02T15:04"), boolToInt(s.done), s.assigned, s.owner, "ru"); err != nil {
				return err
			}
		}
	}
	return nil
}

// CloseDB закрывает активное соединение с базой данных.
func CloseDB() {
	if db != nil {
		_ = db.Close()
	}
}
func respond(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
func decodeJSON(r *http.Request, target interface{}) error {
	d := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	d.DisallowUnknownFields()
	return d.Decode(target)
}

// Health возвращает состояние доступности REST API.
func Health(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, map[string]string{"status": "ok"})
}
func currentUserID(r *http.Request) int { id, _ := r.Context().Value(userIDKey).(int); return id }

// RequireAuth возвращает промежуточный HTTP-обработчик,
// проверяющий авторизацию пользователя.
//
// Обработчик извлекает токен из заголовка Authorization,
// проверяет наличие соответствующей сессии в базе данных
// и срок её действия.
//
// При успешной проверке идентификатор пользователя
// добавляется в контекст запроса, после чего управление
// передаётся следующему обработчику.
//
// При отсутствии или недействительности токена
// возвращается HTTP-ответ со статусом 401.
//
// next — HTTP-обработчик, который должен выполняться
// после успешной проверки авторизации.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(header, "Bearer ") {
			respond(w, 401, map[string]string{"error": "Требуется вход в аккаунт"})
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		var id int
		var expiry string
		err := db.QueryRow("SELECT user_id,expires_at FROM sessions WHERE token=?", token).Scan(&id, &expiry)
		if err != nil {
			respond(w, 401, map[string]string{"error": "Сессия недействительна. Войдите снова"})
			return
		}
		expires, err := time.Parse(time.RFC3339, expiry)
		if err != nil || time.Now().After(expires) {
			_, _ = db.Exec("DELETE FROM sessions WHERE token=?", token)
			respond(w, 401, map[string]string{"error": "Срок действия сессии истёк. Войдите снова"})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userIDKey, id)))
	})
}
func createSession(userID int) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	_, err := db.Exec("INSERT INTO sessions(token,user_id,expires_at) VALUES(?,?,?)", token, userID, time.Now().Add(30*24*time.Hour).Format(time.RFC3339))
	return token, err
}

// Me возвращает сведения о пользователе, которому принадлежит текущая сессия.
func Me(w http.ResponseWriter, r *http.Request) {
	var u models.User
	err := db.QueryRow("SELECT id,name,email FROM users WHERE id=?", currentUserID(r)).Scan(&u.ID, &u.Name, &u.Email)
	if err != nil {
		respond(w, 401, map[string]string{"error": "Пользователь не найден"})
		return
	}
	respond(w, 200, u)
}

// LoginUser проверяет электронную почту и пароль и создаёт пользовательскую сессию.
func LoginUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &in); err != nil {
		respond(w, 400, map[string]string{"error": "Некорректные данные входа"})
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	var u models.User
	var hash string
	err := db.QueryRow("SELECT id,name,email,password_hash FROM users WHERE email=?", in.Email).Scan(&u.ID, &u.Name, &u.Email, &hash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		respond(w, 401, map[string]string{"error": "Неверная почта или пароль"})
		return
	}
	token, err := createSession(u.ID)
	if err != nil {
		respond(w, 500, map[string]string{"error": "Не удалось создать сессию"})
		return
	}
	respond(w, 200, map[string]interface{}{"token": token, "user": u})
}

// LogoutUser удаляет токен текущей сессии и завершает вход пользователя.
func LogoutUser(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	_, _ = db.Exec("DELETE FROM sessions WHERE token=?", token)
	respond(w, 200, map[string]string{"message": "Вы вышли из аккаунта"})
}

// RegisterUser проверяет регистрационные данные, сохраняет хеш пароля и создаёт сессию.
func RegisterUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &in); err != nil {
		respond(w, 400, map[string]string{"error": "Некорректные данные регистрации"})
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if len(in.Name) < 2 || !strings.Contains(in.Email, "@") || len(in.Password) < 6 {
		respond(w, 400, map[string]string{"error": "Укажите имя, корректную почту и пароль не короче 6 символов"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		respond(w, 500, map[string]string{"error": "Не удалось защитить пароль"})
		return
	}
	res, err := db.Exec("INSERT INTO users(name,email,password_hash) VALUES(?,?,?)", in.Name, in.Email, string(hash))
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			respond(w, 409, map[string]string{"error": "Пользователь с такой почтой уже зарегистрирован"})
			return
		}
		respond(w, 500, map[string]string{"error": "Не удалось зарегистрировать пользователя"})
		return
	}
	id, _ := res.LastInsertId()
	token, err := createSession(int(id))
	if err != nil {
		respond(w, 500, map[string]string{"error": "Аккаунт создан, но не удалось начать сессию"})
		return
	}
	respond(w, 201, map[string]interface{}{"token": token, "user": models.User{ID: int(id), Name: in.Name, Email: in.Email}})
}

// GetAllUsers возвращает список пользователей, доступный авторизованному клиенту.
func GetAllUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id,name,email FROM users ORDER BY name")
	if err != nil {
		respond(w, 500, map[string]string{"error": "Не удалось получить пользователей"})
		return
	}
	defer rows.Close()
	out := []models.User{}
	for rows.Next() {
		var u models.User
		if err := rows.Scan(&u.ID, &u.Name, &u.Email); err != nil {
			respond(w, 500, map[string]string{"error": "Ошибка чтения пользователей"})
			return
		}
		out = append(out, u)
	}
	respond(w, 200, out)
}

// GetAllWorkers возвращает список ответственных лиц из базы данных.
func GetAllWorkers(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id,name FROM workers ORDER BY name")
	if err != nil {
		respond(w, 500, map[string]string{"error": "Не удалось получить ответственных"})
		return
	}
	defer rows.Close()
	out := []models.Worker{}
	for rows.Next() {
		var x models.Worker
		if err := rows.Scan(&x.ID, &x.Name); err != nil {
			respond(w, 500, map[string]string{"error": "Ошибка чтения ответственных"})
			return
		}
		out = append(out, x)
	}
	respond(w, 200, out)
}

// GetAllTasks загружает задачи текущего пользователя с учётом выбранного языка отображения.
func GetAllTasks(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	lang := normalizeLanguage(r.URL.Query().Get("language"))
	rows, err := db.Query(`SELECT t.id,CASE WHEN ?=t.source_language THEN t.text_task ELSE COALESCE(tr.text_task,t.text_task) END,CASE WHEN ?=t.source_language THEN t.comment ELSE COALESCE(tr.comment,t.comment) END,t.worker_id,t.time,t.status,t.user_id,CASE WHEN ?=t.source_language OR tr.task_id IS NOT NULL THEN ? ELSE t.source_language END FROM tasks t LEFT JOIN task_translations tr ON tr.task_id=t.id AND tr.language=? WHERE t.owner_id=? ORDER BY CASE WHEN t.time='' THEN 1 ELSE 0 END,t.time,t.id DESC`, lang, lang, lang, lang, lang, uid)
	if err != nil {
		respond(w, 500, map[string]string{"error": "Не удалось загрузить задачи"})
		return
	}
	defer rows.Close()
	out := []models.Task{}
	for rows.Next() {
		var t models.Task
		var status int
		if err := rows.Scan(&t.ID, &t.TextTask, &t.Comment, &t.WorkerID, &t.Time, &status, &t.UserID, &t.Language); err != nil {
			respond(w, 500, map[string]string{"error": "Ошибка чтения задач"})
			return
		}
		t.Status = status == 1
		out = append(out, t)
	}
	respond(w, 200, out)
}

// CreateTask проверяет и сохраняет новую задачу, связывая её с владельцем текущей сессии.
func CreateTask(w http.ResponseWriter, r *http.Request) {
	var t models.Task
	if err := decodeJSON(r, &t); err != nil {
		respond(w, 400, map[string]string{"error": "Некорректные данные задачи"})
		return
	}
	t.TextTask = strings.TrimSpace(t.TextTask)
	if t.TextTask == "" {
		respond(w, 400, map[string]string{"error": "Название задачи обязательно"})
		return
	}
	t.Language = normalizeLanguage(t.Language)
	if t.UserID != 0 {
		var n int
		if err := db.QueryRow("SELECT COUNT(*) FROM users WHERE id=?", t.UserID).Scan(&n); err != nil || n == 0 {
			respond(w, 400, map[string]string{"error": "Выбранный пользователь не найден"})
			return
		}
	}
	res, err := db.Exec("INSERT INTO tasks(text_task,comment,worker_id,time,status,user_id,owner_id,source_language) VALUES(?,?,?,?,?,?,?,?)", t.TextTask, t.Comment, t.WorkerID, t.Time, boolToInt(t.Status), t.UserID, currentUserID(r), t.Language)
	if err != nil {
		respond(w, 500, map[string]string{"error": "Не удалось создать задачу"})
		return
	}
	id, _ := res.LastInsertId()
	t.ID = int(id)
	respond(w, 201, t)
}

// UpdateTask изменяет поля задачи или её статус после проверки принадлежности текущему пользователю.
func UpdateTask(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || id < 1 {
		respond(w, 400, map[string]string{"error": "Некорректный идентификатор"})
		return
	}
	uid := currentUserID(r)
	var exists int
	if err = db.QueryRow("SELECT COUNT(*) FROM tasks WHERE id=? AND owner_id=?", id, uid).Scan(&exists); err != nil || exists == 0 {
		respond(w, 404, map[string]string{"error": "Задача не найдена"})
		return
	}
	var p map[string]json.RawMessage
	if err = decodeJSON(r, &p); err != nil {
		respond(w, 400, map[string]string{"error": "Некорректные данные"})
		return
	}
	if raw, ok := p["status"]; ok && len(p) == 1 {
		var status bool
		if json.Unmarshal(raw, &status) != nil {
			respond(w, 400, map[string]string{"error": "Некорректный статус"})
			return
		}
		_, err = db.Exec("UPDATE tasks SET status=? WHERE id=? AND owner_id=?", boolToInt(status), id, uid)
		if err != nil {
			respond(w, 500, map[string]string{"error": "Не удалось изменить статус"})
			return
		}
		respond(w, 200, map[string]string{"message": "Статус обновлён"})
		return
	}
	var t models.Task
	data, _ := json.Marshal(p)
	if json.Unmarshal(data, &t) != nil {
		respond(w, 400, map[string]string{"error": "Некорректные данные задачи"})
		return
	}
	t.TextTask = strings.TrimSpace(t.TextTask)
	if t.TextTask == "" {
		respond(w, 400, map[string]string{"error": "Название задачи обязательно"})
		return
	}
	var baseLanguage string
	if err = db.QueryRow("SELECT source_language FROM tasks WHERE id=? AND owner_id=?", id, uid).Scan(&baseLanguage); err != nil {
		respond(w, 404, map[string]string{"error": "Задача не найдена"})
		return
	}
	if t.Language == "" || t.Language == baseLanguage {
		_, err = db.Exec("UPDATE tasks SET text_task=?,comment=?,worker_id=?,time=?,user_id=? WHERE id=? AND owner_id=?", t.TextTask, t.Comment, t.WorkerID, t.Time, t.UserID, id, uid)
	} else {
		_, err = db.Exec(`INSERT INTO task_translations(task_id,language,text_task,comment) VALUES(?,?,?,?) ON CONFLICT(task_id,language) DO UPDATE SET text_task=excluded.text_task,comment=excluded.comment`, id, t.Language, t.TextTask, t.Comment)
		if err == nil {
			_, err = db.Exec("UPDATE tasks SET worker_id=?,time=?,user_id=? WHERE id=? AND owner_id=?", t.WorkerID, t.Time, t.UserID, id, uid)
		}
	}
	if err != nil {
		respond(w, 500, map[string]string{"error": "Не удалось обновить задачу"})
		return
	}
	respond(w, 200, map[string]string{"message": "Изменения сохранены"})
}

// DeleteTask удаляет задачу и связанные с ней переводы в одной транзакции.
func DeleteTask(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || id < 1 {
		respond(w, 400, map[string]string{"error": "Некорректный идентификатор"})
		return
	}
	tx, err := db.Begin()
	if err != nil {
		respond(w, 500, map[string]string{"error": "Ошибка базы данных"})
		return
	}
	_, _ = tx.Exec("DELETE FROM task_translations WHERE task_id=?", id)
	res, err := tx.Exec("DELETE FROM tasks WHERE id=? AND owner_id=?", id, currentUserID(r))
	if err != nil {
		_ = tx.Rollback()
		respond(w, 500, map[string]string{"error": "Не удалось удалить задачу"})
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		_ = tx.Rollback()
		respond(w, 404, map[string]string{"error": "Задача не найдена"})
		return
	}
	if err = tx.Commit(); err != nil {
		respond(w, 500, map[string]string{"error": "Не удалось завершить удаление"})
		return
	}
	respond(w, 200, map[string]string{"message": "Задача удалена"})
}
func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
func normalizeLanguage(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "ru", "en", "de":
		return s
	default:
		return "ru"
	}
}

// TranslateTasks получает задачи пользователя, запускает перевод и сохраняет результат отдельно от оригинала.
func TranslateTasks(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SourceLanguage string `json:"sourceLanguage"`
		TargetLanguage string `json:"targetLanguage"`
	}
	if err := decodeJSON(r, &req); err != nil {
		respond(w, 400, map[string]string{"error": "Некорректный запрос на перевод"})
		return
	}
	req.SourceLanguage = strings.ToLower(req.SourceLanguage)
	req.TargetLanguage = strings.ToLower(req.TargetLanguage)
	valid := map[string]bool{"ru": true, "en": true, "de": true}
	if !valid[req.SourceLanguage] || !valid[req.TargetLanguage] || req.SourceLanguage == req.TargetLanguage {
		respond(w, 400, map[string]string{"error": "Поддерживаются русский, английский и немецкий; выберите разные языки"})
		return
	}
	tasks, err := readTasksForTranslation(currentUserID(r), req.SourceLanguage)
	if err != nil {
		respond(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if len(tasks) == 0 {
		respond(w, 200, map[string]string{"message": "Нет задач для перевода"})
		return
	}
	texts := []string{}
	for _, t := range tasks {
		texts = append(texts, t.TextTask, t.Comment)
	}
	translated, err := TranslateWithPython(texts, req.SourceLanguage, req.TargetLanguage)
	if err != nil {
		log.Printf("translation error: %v", err)
		respond(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if len(translated) != len(texts) {
		respond(w, 500, map[string]string{"error": "Переводчик вернул неполный результат"})
		return
	}
	tx, err := db.Begin()
	if err != nil {
		respond(w, 500, map[string]string{"error": "Не удалось сохранить перевод"})
		return
	}
	stmt, err := tx.Prepare(`INSERT INTO task_translations(task_id,language,text_task,comment) VALUES(?,?,?,?) ON CONFLICT(task_id,language) DO UPDATE SET text_task=excluded.text_task,comment=excluded.comment`)
	if err != nil {
		_ = tx.Rollback()
		respond(w, 500, map[string]string{"error": "Не удалось подготовить сохранение"})
		return
	}
	defer stmt.Close()
	for i, t := range tasks {
		if _, err = stmt.Exec(t.ID, req.TargetLanguage, translated[i*2], translated[i*2+1]); err != nil {
			_ = tx.Rollback()
			respond(w, 500, map[string]string{"error": "Не удалось сохранить перевод"})
			return
		}
	}
	if err = tx.Commit(); err != nil {
		respond(w, 500, map[string]string{"error": "Не удалось завершить сохранение"})
		return
	}
	respond(w, 200, map[string]interface{}{"message": fmt.Sprintf("Переведено задач: %d", len(tasks)), "language": req.TargetLanguage, "translated": len(tasks)})
}
func readTasksForTranslation(uid int, lang string) ([]models.Task, error) {
	rows, err := db.Query(`SELECT id,text_task,comment,worker_id,time,status,user_id,source_language FROM tasks WHERE owner_id=? ORDER BY id`, uid)
	if err != nil {
		return nil, err
	}
	tasks := []models.Task{}
	for rows.Next() {
		var t models.Task
		var status int
		if err := rows.Scan(&t.ID, &t.TextTask, &t.Comment, &t.WorkerID, &t.Time, &status, &t.UserID, &t.Language); err != nil {
			rows.Close()
			return nil, err
		}
		t.Status = status == 1
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range tasks {
		if tasks[i].Language == lang {
			continue
		}
		var title, comment string
		err := db.QueryRow("SELECT text_task,comment FROM task_translations WHERE task_id=? AND language=?", tasks[i].ID, lang).Scan(&title, &comment)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("Для задачи №%d нет сохранённого текста на языке %s. Сначала переведите задачи на этот язык", tasks[i].ID, lang)
			}
			return nil, err
		}
		tasks[i].TextTask = title
		tasks[i].Comment = comment
	}
	return tasks, nil
}

// TranslateWithPython передаёт список текстов Python-модулю
// для выполнения перевода между выбранными языками.
//
// Функция формирует JSON-запрос, запускает translator.py,
// ожидает завершения обработки и разбирает полученный ответ.
//
// texts — список строк, которые необходимо перевести.
// source — код исходного языка.
// target — код целевого языка.
//
// Возвращает список переведённых строк и nil при успешном
// выполнении либо nil и ошибку при возникновении проблемы.
func TranslateWithPython(texts []string, source, target string) ([]string, error) {
	python := os.Getenv("PYTHON_BIN")
	if python == "" {
		python = "python"
	}
	script := os.Getenv("TRANSLATOR_SCRIPT")
	if script == "" {
		script = filepath.Join("..", "translator.py")
	}
	payload, err := json.Marshal(map[string]interface{}{"sourceLanguage": source, "targetLanguage": target, "texts": texts})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, script, string(payload))
	output, err := cmd.CombinedOutput()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("превышено время ожидания перевода (10 минут)")
		}
		var result struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(output, &result) == nil && result.Error != "" {
			return nil, fmt.Errorf("%s", result.Error)
		}
		return nil, fmt.Errorf("не удалось запустить Python-переводчик: %v. %s", err, strings.TrimSpace(string(output)))
	}
	var result struct {
		Translated []string `json:"translated"`
		Error      string   `json:"error"`
	}
	if err = json.Unmarshal(output, &result); err != nil {
		return nil, fmt.Errorf("не удалось разобрать ответ переводчика: %w", err)
	}
	if result.Error != "" {
		return nil, fmt.Errorf("%s", result.Error)
	}
	return result.Translated, nil
}
