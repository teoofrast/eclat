import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { Navigate, useLocation } from "react-router-dom";
import { api, ApiError, type User } from "./api";
import { NotFoundPage } from "./pages/NotFoundPage";

interface AuthState {
  /** undefined — ещё не знаем, null — гость. */
  user: User | null | undefined;
  login(email: string, password: string): Promise<void>;
  register(email: string, password: string): Promise<void>;
  logout(): Promise<void>;
}

const AuthContext = createContext<AuthState | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null | undefined>(undefined);

  useEffect(() => {
    api
      .me()
      .then(setUser)
      .catch((err) => {
        if (!(err instanceof ApiError && err.status === 401)) {
          console.error(err);
        }
        setUser(null);
      });
  }, []);

  const value: AuthState = {
    user,
    login: async (email, password) => setUser(await api.login(email, password)),
    register: async (email, password) => setUser(await api.register(email, password)),
    logout: async () => {
      await api.logout();
      setUser(null);
    },
  };
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used inside AuthProvider");
  }
  return ctx;
}

/**
 * Пускает только вошедших (а с admin — только администраторов).
 * Админские страницы для всех остальных выглядят как несуществующие.
 */
export function Protected({ admin = false, children }: { admin?: boolean; children: ReactNode }) {
  const { user } = useAuth();
  const location = useLocation();
  if (user === undefined) {
    return <p className="muted">Загрузка…</p>;
  }
  if (admin && user?.role !== "admin") {
    return <NotFoundPage />;
  }
  if (user === null) {
    return <Navigate to="/login" state={{ from: location.pathname }} replace />;
  }
  return <>{children}</>;
}
