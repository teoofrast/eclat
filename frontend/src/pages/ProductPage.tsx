import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { api, errorMessage, type ProductDetail } from "../api";
import { Price } from "../Price";
import { useLoad } from "../useLoad";
import { NotFoundPage } from "./NotFoundPage";
import { ProductImage, ProductLabel } from "./CatalogPage";

export function ProductPage() {
  const id = useParams().id ?? "";
  const { data: product, error, notFound } = useLoad(() => api.product(id), [id]);
  const [quantity, setQuantity] = useState(1);
  const [cartError, setCartError] = useState<string | null>(null);
  const [added, setAdded] = useState(false);

  if (notFound) return <NotFoundPage />;
  if (error) return <p className="error">{error}</p>;
  if (!product) return <p className="muted">Загрузка…</p>;

  async function addToCart() {
    setCartError(null);
    try {
      // Сервер задаёт количество, а не прибавляет — учитываем то, что уже в корзине.
      const cart = await api.cart();
      const inCart = cart.items.find((it) => it.product.id === id)?.quantity ?? 0;
      await api.setCartItem(id, inCart + quantity);
      setAdded(true);
    } catch (err) {
      setCartError(errorMessage(err));
    }
  }

  return (
    <div className="product-page">
      <Gallery key={product.id} product={product} />
      <div className="form">
        <ProductLabel product={product} />
        <h1>{product.name}</h1>
        <strong className="price">
          <Price product={product} />
        </strong>
        <p className="description">{product.description}</p>
        {product.stock > 0 ? (
          <>
            <p className="muted">В наличии: {product.stock}</p>
            <div className="row left">
              <input
                type="number"
                className="qty"
                min={1}
                max={product.stock}
                value={quantity}
                onChange={(e) => {
                  setQuantity(Math.max(1, Math.min(product.stock, Number(e.target.value) || 1)));
                  setAdded(false);
                }}
              />
              <button className="wide" onClick={addToCart}>
                В корзину
              </button>
            </div>
            {added && (
              <p className="success">
                Добавлено. <Link to="/cart">Перейти в корзину</Link>
              </p>
            )}
            {cartError && <p className="error">{cartError}</p>}
          </>
        ) : (
          <p className="muted">Нет в наличии</p>
        )}
      </div>
    </div>
  );
}

/** Фото товара: большое и, если фото несколько, ряд миниатюр под ним. */
function Gallery({ product }: { product: ProductDetail }) {
  const [selected, setSelected] = useState(0);
  if (product.images.length < 2) {
    return <ProductImage product={product} />;
  }
  const current = product.images[selected] ?? product.images[0];
  return (
    <div className="gallery">
      <img className="product-image" src={current.url} alt={product.name} />
      <div className="gallery-thumbs">
        {product.images.map((img, i) => (
          <button
            key={img.id}
            type="button"
            className={img.id === current.id ? "gallery-thumb active" : "gallery-thumb"}
            aria-label={`Фото ${i + 1} из ${product.images.length}`}
            aria-pressed={img.id === current.id}
            onClick={() => setSelected(i)}
          >
            <img src={img.url} alt="" loading="lazy" />
          </button>
        ))}
      </div>
    </div>
  );
}
