import { Link } from "react-router-dom";
import { api } from "../api";
import { CategoryMenu } from "../CategoryMenu";
import { useLoad } from "../useLoad";
import { ProductCard } from "./CatalogPage";

// Тексты баннера — заглушки: замените на свои.
const HERO_TITLE = "Добро пожаловать в Eclat";
const HERO_SUBTITLE = "Выбирайте в каталоге и оформляйте заказ онлайн";

const LATEST_COUNT = 4;

export function HomePage() {
  // Каталог отдаёт товары от новых к старым — берём первые.
  const { data, error } = useLoad(() => api.products(), []);
  const latest = data?.items.slice(0, LATEST_COUNT);

  return (
    <>
      <section className="hero">
        <div className="container hero-inner">
          <p className="eyebrow">Eclat</p>
          <h1>{HERO_TITLE}</h1>
          <p className="hero-subtitle">{HERO_SUBTITLE}</p>
          <Link to="/catalog" className="button light">
            Перейти в каталог
          </Link>
        </div>
      </section>

      <div className="container">
        <CategoryMenu />
      </div>

      <section className="section">
        <div className="container">
          <div className="section-head">
            <div>
              <h2>Новинки</h2>
              <p className="muted">Последние поступления</p>
            </div>
            <Link to="/catalog" className="more">
              Смотреть все
            </Link>
          </div>
          {error && <p className="error">{error}</p>}
          {latest && latest.length === 0 && <p className="empty">Товаров пока нет.</p>}
          <div className="grid">
            {latest?.map((p) => (
              <ProductCard key={p.id} product={p} />
            ))}
          </div>
        </div>
      </section>
    </>
  );
}
