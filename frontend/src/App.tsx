import type { ReactNode } from "react";
import { Link, NavLink, Route, Routes, useNavigate } from "react-router-dom";
import { Protected, useAuth } from "./auth";
import logoUrl from "./assets/logo.png";
import { AdminCategoriesPage } from "./pages/AdminCategoriesPage";
import { AdminOrdersPage } from "./pages/AdminOrdersPage";
import { AdminProductFormPage } from "./pages/AdminProductFormPage";
import { AdminProductsPage } from "./pages/AdminProductsPage";
import { AuthPage } from "./pages/AuthPage";
import { CartPage } from "./pages/CartPage";
import { CatalogPage } from "./pages/CatalogPage";
import { HomePage } from "./pages/HomePage";
import { NotFoundPage } from "./pages/NotFoundPage";
import { OrdersPage } from "./pages/OrdersPage";
import { ProductPage } from "./pages/ProductPage";

/** Обычная страница в колонке; главная рисует себя сама, на всю ширину. */
function page(content: ReactNode) {
  return <div className="container page">{content}</div>;
}

export function App() {
  return (
    <>
      <Header />
      <main>
        <Routes>
          <Route path="/" element={<HomePage />} />
          <Route path="/catalog" element={page(<CatalogPage />)} />
          <Route path="/products/:id" element={page(<ProductPage />)} />
          <Route path="/login" element={page(<AuthPage mode="login" />)} />
          <Route path="/register" element={page(<AuthPage mode="register" />)} />
          <Route path="/cart" element={page(<CartPage />)} />
          <Route path="/orders" element={page(<OrdersPage />)} />
          <Route path="/admin/products" element={page(<Protected admin><AdminProductsPage /></Protected>)} />
          <Route path="/admin/products/new" element={page(<Protected admin><AdminProductFormPage /></Protected>)} />
          <Route path="/admin/products/:id" element={page(<Protected admin><AdminProductFormPage /></Protected>)} />
          <Route path="/admin/categories" element={page(<Protected admin><AdminCategoriesPage /></Protected>)} />
          <Route path="/admin/orders" element={page(<Protected admin><AdminOrdersPage /></Protected>)} />
          <Route path="*" element={page(<NotFoundPage />)} />
        </Routes>
      </main>
      <Footer />
    </>
  );
}

function Header() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();

  async function handleLogout() {
    await logout();
    navigate("/");
  }

  return (
    <header className="header">
      <div className="topbar">
        <div className="container topbar-inner">
          <span>Интернет-магазин Eclat</span>
          <div className="topbar-links">
            {user ? (
              <>
                <span className="topbar-email">{user.email}</span>
                <button className="link" onClick={handleLogout}>
                  Выйти
                </button>
              </>
            ) : (
              user === null && (
                <>
                  <Link to="/login">Войти</Link>
                  <Link to="/register">Регистрация</Link>
                </>
              )
            )}
          </div>
        </div>
      </div>
      <div className="container header-inner">
        <Link to="/" className="logo">
          <img src={logoUrl} alt="Éclat accessories" width={438} height={218} />
        </Link>
        <nav className="nav">
          <NavLink to="/catalog">Каталог</NavLink>
          {user?.role === "admin" && <NavLink to="/admin/products">Товары</NavLink>}
          {user?.role === "admin" && <NavLink to="/admin/categories">Категории</NavLink>}
          {user?.role === "admin" && <NavLink to="/admin/orders">Заказы</NavLink>}
        </nav>
        <div className="nav">
          <NavLink to="/orders">Мои заказы</NavLink>
          <NavLink to="/cart">Корзина</NavLink>
        </div>
      </div>
    </header>
  );
}

function Footer() {
  const { user } = useAuth();
  return (
    <footer className="footer">
      <div className="container footer-inner">
        <div>
          <img className="logo-footer" src={logoUrl} alt="Éclat accessories" width={438} height={218} />
          <p className="muted">Интернет-магазин</p>
        </div>
        <div className="footer-col">
          <h3>Магазин</h3>
          <Link to="/catalog">Каталог</Link>
          <Link to="/cart">Корзина</Link>
        </div>
        <div className="footer-col">
          <h3>Аккаунт</h3>
          <Link to="/orders">Мои заказы</Link>
          {!user && (
            <>
              <Link to="/login">Войти</Link>
              <Link to="/register">Регистрация</Link>
            </>
          )}
        </div>
      </div>
      <div className="container footer-bottom">© {new Date().getFullYear()} Eclat</div>
    </footer>
  );
}
