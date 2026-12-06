import { Link } from "react-router-dom";
import { api } from "./api";
import { useLoad } from "./useLoad";

/** Меню категорий: ссылки в каталог. active — id выбранной категории, null — «Все товары». */
export function CategoryMenu({ active }: { active?: number | null }) {
  const { data: categories } = useLoad(() => api.categories(), []);
  // Пока категорий нет, меню не из чего собирать.
  if (!categories || categories.length === 0) return null;

  return (
    <nav className="nav category-menu" aria-label="Категории">
      <Link to="/catalog" className={active === null ? "active" : undefined}>
        Все товары
      </Link>
      {categories.map((c) => (
        <Link key={c.id} to={`/catalog?category=${c.id}`} className={active === c.id ? "active" : undefined}>
          {c.name}
        </Link>
      ))}
    </nav>
  );
}
