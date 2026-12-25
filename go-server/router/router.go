package router

import (
	"github.com/gorilla/mux"
	"example.com/todo-ai/middleware"
	"net/http"
	"os"
	"path/filepath"
)

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := os.Getenv("CORS_ORIGIN")
		if origin == "" {
			origin = "http://localhost:3000"
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Router формирует маршруты REST API, подключает CORS и защищает приватные маршруты авторизацией.
func Router() http.Handler {
	r := mux.NewRouter()
	r.Use(cors)
	r.HandleFunc("/api/health", middleware.Health).Methods("GET", "OPTIONS")
	r.HandleFunc("/api/register", middleware.RegisterUser).Methods("POST", "OPTIONS")
	r.HandleFunc("/api/login", middleware.LoginUser).Methods("POST", "OPTIONS")
	protected := r.PathPrefix("/api").Subrouter()
	protected.Use(middleware.RequireAuth)
	protected.HandleFunc("/me", middleware.Me).Methods("GET", "OPTIONS")
	protected.HandleFunc("/logout", middleware.LogoutUser).Methods("POST", "OPTIONS")
	protected.HandleFunc("/task", middleware.GetAllTasks).Methods("GET", "OPTIONS")
	protected.HandleFunc("/task", middleware.CreateTask).Methods("POST", "OPTIONS")
	protected.HandleFunc("/task/{id}", middleware.UpdateTask).Methods("PUT", "OPTIONS")
	protected.HandleFunc("/task/{id}", middleware.DeleteTask).Methods("DELETE", "OPTIONS")
	protected.HandleFunc("/workers", middleware.GetAllWorkers).Methods("GET", "OPTIONS")
	protected.HandleFunc("/users", middleware.GetAllUsers).Methods("GET", "OPTIONS")
	protected.HandleFunc("/translateTasks", middleware.TranslateTasks).Methods("POST", "OPTIONS")
	buildDir := filepath.Join("..", "client", "build")
	if info, err := os.Stat(buildDir); err == nil && info.IsDir() {
		fs := http.FileServer(http.Dir(buildDir))
		r.PathPrefix("/").Handler(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			p := filepath.Join(buildDir, filepath.Clean(req.URL.Path))
			if req.URL.Path != "/" {
				if _, e := os.Stat(p); e == nil {
					fs.ServeHTTP(w, req)
					return
				}
			}
			http.ServeFile(w, req, filepath.Join(buildDir, "index.html"))
		}))
	}
	return r
}
