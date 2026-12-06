import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { api, type Product } from "../api";
import { CategoryMenu } from "../CategoryMenu";
import { Price } from "../Price";
import { useLoad } from "../useLoad";

export function CatalogPage() {
  const [input, setInput] = useState("");
  const [query, setQuery] = useState("");

  // Не дёргаем сервер на каждую букву.
  useEffect(() => {
    const timer = setTimeout(() => setQuery(input.trim()), 300);
    return () => clearTimeout(timer);
  }, [input]);

  // Категория живёт в адресе (/catalog?category=3), чтобы на неё можно было сослаться из меню.
  const [params] = useSearchParams();
  const categoryParam = Number(params.get("category"));
  const categoryId = Number.isInteger(categoryParam) && categoryParam > 0 ? categoryParam : null;

  const { data, error } = useLoad(() => api.products(query, categoryId), [query, categoryId]);

  return (
    <>
      <div className="row">
        <h1>Каталог</h1>
        <input
          type="search"
          className="search"
          placeholder="Поиск по названию"
          value={input}
          onChange={(e) => setInput(e.target.value)}
        />
      </div>
      <CategoryMenu active={categoryId} />
      {error && <p className="error">{error}</p>}
      {data && data.items.length === 0 && (
        <p className="empty">
          {query ? "Ничего не найдено." : categoryId === null ? "Товаров пока нет." : "В этой категории пока нет товаров."}
        </p>
      )}
      <div className="grid">
        {data?.items.map((p) => (
          <ProductCard key={p.id} product={p} />
        ))}
      </div>
    </>
  );
}

export function ProductCard({ product }: { product: Product }) {
  return (
    <Link to={`/products/${product.id}`} className={product.stock === 0 ? "product-card sold-out" : "product-card"}>
      <ProductImage product={product} />
      <ProductLabel product={product} />
      <div className="product-card-body">
        <span className="product-name">{product.name}</span>
        <span className="product-price">
          <Price product={product} />
        </span>
        {product.stock === 0 && <span className="muted">Нет в наличии</span>}
      </div>
    </Link>
  );
}

/** Цветной лейбл товара, заданный в админке; без лейбла ничего не рисует. */
export function ProductLabel({ product }: { product: Product }) {
  return product.label ? <span className={`product-label ${product.labelColor}`}>{product.label}</span> : null;
}

export function ProductImage({ product }: { product: Product }) {
  return product.imageUrl ? (
    <img className="product-image" src={product.imageUrl} alt={product.name} loading="lazy" />
  ) : (
    <div className="product-image placeholder">Нет фото</div>
  );
}
