import { useState } from "react";
import { Link } from "react-router-dom";
import { api, errorMessage, type Product } from "../api";
import { Price } from "../Price";
import { useLoad } from "../useLoad";
import { ProductLabel } from "./CatalogPage";

export function AdminProductsPage() {
  const { data, error: loadError, reload } = useLoad(() => api.admin.products(), []);
  const { data: categories } = useLoad(() => api.categories(), []);
  const categoryNames = new Map(categories?.map((c) => [c.id, c.name]));
  const [error, setError] = useState<string | null>(null);

  async function run(action: () => Promise<void>) {
    setError(null);
    try {
      await action();
      reload();
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  function removeForever(product: Product) {
    if (confirm(`Удалить товар «${product.name}» навсегда? Восстановить его будет нельзя.`)) {
      run(() => api.admin.deleteProductPermanently(product.id));
    }
  }

  return (
    <>
      <div className="row">
        <h1>Товары</h1>
        <Link to="/admin/products/new" className="button">
          Добавить товар
        </Link>
      </div>
      {(loadError || error) && <p className="error">{loadError || error}</p>}
      {data && data.items.length === 0 && <p className="empty">Товаров пока нет — добавьте первый.</p>}
      {data && data.items.length > 0 && (
        <table>
          <thead>
            <tr>
              <th />
              <th>Название</th>
              <th>Категория</th>
              <th>Цена</th>
              <th>Остаток</th>
              <th title="Штук в неоплаченных заказах. Они уже списаны с остатка">В брони</th>
              <th>В каталоге</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {data.items.map((p) => (
              <tr key={p.id} className={p.deletedAt ? "deleted" : undefined}>
                <td>{p.imageUrl && <img className="thumb" src={p.imageUrl} alt="" />}</td>
                <td>
                  <Link to={`/admin/products/${p.id}`}>{p.name}</Link>{" "}
                  <span className="static-label">
                    <ProductLabel product={p} />
                  </span>
                </td>
                <td>{(p.categoryId !== null && categoryNames.get(p.categoryId)) || "—"}</td>
                <td>
                  <Price product={p} />
                </td>
                <td>{p.stock}</td>
                <td>{p.reserved > 0 ? p.reserved : "—"}</td>
                <td>{p.deletedAt ? "Удалён" : p.active ? "Да" : "Скрыт"}</td>
                <td>
                  <div className="row-actions">
                    {p.deletedAt ? (
                      <button className="link" onClick={() => run(() => api.admin.restoreProduct(p.id))}>
                        Восстановить
                      </button>
                    ) : (
                      <button className="link" onClick={() => run(() => api.admin.trashProduct(p.id))}>
                        Удалить
                      </button>
                    )}
                    <button className="link danger" onClick={() => removeForever(p)}>
                      Удалить навсегда
                    </button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </>
  );
}
