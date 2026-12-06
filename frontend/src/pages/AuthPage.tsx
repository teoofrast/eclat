import { useState, type FormEvent } from "react";
import { Link, Navigate, useLocation } from "react-router-dom";
import { errorMessage } from "../api";
import { useAuth } from "../auth";

export function AuthPage({ mode }: { mode: "login" | "register" }) {
  const { user, login, register } = useAuth();
  const location = useLocation();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  if (user) {
    const from = (location.state as { from?: string } | null)?.from ?? "/";
    return <Navigate to={from} replace />;
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await (mode === "login" ? login(email, password) : register(email, password));
    } catch (err) {
      setError(errorMessage(err));
      setBusy(false);
    }
  }

  const isLogin = mode === "login";
  return (
    <form className="card form narrow" onSubmit={handleSubmit}>
      <h1>{isLogin ? "Вход" : "Регистрация"}</h1>
      <label>
        Email
        <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required autoComplete="email" />
      </label>
      <label>
        Пароль
        <input
          type="password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          required
          minLength={isLogin ? undefined : 8}
          autoComplete={isLogin ? "current-password" : "new-password"}
        />
      </label>
      {error && <p className="error">{error}</p>}
      <button type="submit" disabled={busy}>
        {isLogin ? "Войти" : "Зарегистрироваться"}
      </button>
      <p className="muted">
        {isLogin ? (
          <>
            Нет аккаунта? <Link to="/register" state={location.state}>Зарегистрируйтесь</Link>
          </>
        ) : (
          <>
            Уже есть аккаунт? <Link to="/login" state={location.state}>Войдите</Link>
          </>
        )}
      </p>
    </form>
  );
}
