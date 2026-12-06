import { useRef, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { api, errorMessage, finalPriceMinor, newIdempotencyKey, type Cart, type Order } from "../api";
import { formatPrice } from "../format";
import { Price } from "../Price";
import { useAuth } from "../auth";
import { useLoad } from "../useLoad";

export function CartPage() {
  const { data: cart, error: loadError, setData: setCart } = useLoad(() => api.cart(), []);
  const [error, setError] = useState<string | null>(null);
  const [order, setOrder] = useState<Order | null>(null);
  const { user } = useAuth();

  async function update(action: () => Promise<Cart>) {
    setError(null);
    try {
      setCart(await action());
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  if (order) {
    return (
      <div className="card form narrow">
        <h1>Заказ №{order.id} оформлен</h1>
        <p>Сумма: {formatPrice(order.totalMinor)}. Мы свяжемся с вами по телефону {order.phone}.</p>
        <p className="muted">Заказ ждёт оплаты один час, после этого он отменяется автоматически.</p>
        <Link to="/orders">Мои заказы</Link>
        {!user && (
          <p className="muted">
            Заказ виден только в этом браузере. <Link to="/register">Зарегистрируйтесь</Link>, чтобы он сохранился в
            аккаунте.
          </p>
        )}
      </div>
    );
  }
  if (loadError) return <p className="error">{loadError}</p>;
  if (!cart) return <p className="muted">Загрузка…</p>;
  if (cart.items.length === 0) {
    return (
      <>
        <h1>Корзина</h1>
        <p className="empty">
          Корзина пуста. <Link to="/catalog">Перейти в каталог</Link>
        </p>
      </>
    );
  }

  return (
    <>
      <h1>Корзина</h1>
      {error && <p className="error">{error}</p>}
      <table>
        <thead>
          <tr>
            <th>Товар</th>
            <th>Цена</th>
            <th>Количество</th>
            <th>Сумма</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {cart.items.map(({ product, quantity }) => (
            <tr key={product.id}>
              <td>
                <Link to={`/products/${product.id}`}>{product.name}</Link>
              </td>
              <td>
                <Price product={product} />
              </td>
              <td>
                <input
                  type="number"
                  className="qty"
                  min={1}
                  max={product.stock}
                  value={quantity}
                  onChange={(e) => {
                    const next = Number(e.target.value);
                    if (Number.isInteger(next) && next >= 1) {
                      void update(() => api.setCartItem(product.id, next));
                    }
                  }}
                />
              </td>
              <td>{formatPrice(finalPriceMinor(product) * quantity)}</td>
              <td>
                <button className="link" onClick={() => update(() => api.removeCartItem(product.id))}>
                  Убрать
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="total">Итого: {formatPrice(cart.totalMinor)}</p>
      <CheckoutForm onDone={setOrder} />
    </>
  );
}

function CheckoutForm({ onDone }: { onDone(order: Order): void }) {
  const [customerName, setCustomerName] = useState("");
  const [phone, setPhone] = useState("");
  const [address, setAddress] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // Один ключ на всю попытку оформления: если ответ потерялся и пользователь
  // нажал кнопку ещё раз, сервер вернёт тот же заказ.
  const idempotencyKey = useRef(newIdempotencyKey());

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      onDone(await api.checkout({ customerName, phone, address }, idempotencyKey.current));
    } catch (err) {
      setError(errorMessage(err));
      setBusy(false);
    }
  }

  return (
    <form className="card form narrow" onSubmit={handleSubmit}>
      <h2>Оформление заказа</h2>
      <label>
        Имя получателя
        <input value={customerName} onChange={(e) => setCustomerName(e.target.value)} required maxLength={200} />
      </label>
      <label>
        Телефон
        <input type="tel" value={phone} onChange={(e) => setPhone(e.target.value)} required maxLength={30} />
      </label>
      <label>
        Адрес доставки (необязательно)
        <textarea value={address} onChange={(e) => setAddress(e.target.value)} maxLength={500} rows={3} />
      </label>
      {error && <p className="error">{error}</p>}
      <button type="submit" disabled={busy}>
        Оформить заказ
      </button>
    </form>
  );
}
