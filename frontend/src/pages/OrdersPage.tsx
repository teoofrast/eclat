import { useState, type FormEvent, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, errorMessage, type Order } from "../api";
import { useAuth } from "../auth";
import { formatDate, formatPrice, orderStatusLabels } from "../format";
import { useLoad } from "../useLoad";

export function OrdersPage() {
  const { data: orders, error: loadError, setData } = useLoad(() => api.orders(), []);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const { user } = useAuth();

  function replace(updated: Order) {
    setData((orders ?? []).map((o) => (o.id === updated.id ? updated : o)));
  }

  async function cancel(order: Order) {
    if (!confirm(`Отменить заказ №${order.id}? Вернуть его потом будет нельзя.`)) {
      return;
    }
    setError(null);
    try {
      replace(await api.cancelOrder(order.id));
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  return (
    <>
      <h1>Мои заказы</h1>
      {(loadError || error) && <p className="error">{loadError || error}</p>}
      {orders && orders.length === 0 && <p className="empty">Заказов пока нет.</p>}
      {user === null && (
        <p className="muted">
          Здесь видны заказы, оформленные в этом браузере. <Link to="/login">Войдите</Link> или{" "}
          <Link to="/register">зарегистрируйтесь</Link>, чтобы они сохранились в аккаунте.
        </p>
      )}
      {orders?.map((o) =>
        o.id === editingId ? (
          <OrderEditor
            key={o.id}
            order={o}
            onSaved={(updated) => {
              replace(updated);
              setEditingId(null);
            }}
            onClose={() => setEditingId(null)}
          />
        ) : (
          <OrderCard
            key={o.id}
            order={o}
            footer={
              o.editable && (
                <div className="row-actions">
                  <button
                    className="link"
                    onClick={() => {
                      setError(null);
                      setEditingId(o.id);
                    }}
                  >
                    Изменить заказ
                  </button>
                  <button className="link danger" onClick={() => cancel(o)}>
                    Отменить заказ
                  </button>
                </div>
              )
            }
          >
            <span className={`badge ${o.status}`}>{orderStatusLabels[o.status]}</span>
          </OrderCard>
        ),
      )}
    </>
  );
}

/** Карточка заказа; children — то, что показать на месте статуса, footer — под итогом. */
export function OrderCard({ order, children, footer }: { order: Order; children: ReactNode; footer?: ReactNode }) {
  return (
    <div className="card order">
      <div className="row">
        <strong>
          Заказ №{order.id} <span className="muted">от {formatDate(order.createdAt)}</span>
        </strong>
        {children}
      </div>
      <p className="muted">
        {[order.customerName, order.phone, order.address].filter(Boolean).join(", ")}
      </p>
      <ul>
        {order.items.map((it) => (
          <li key={it.id}>
            {it.name} — {it.quantity} × {formatPrice(it.priceMinor)}
          </li>
        ))}
      </ul>
      <strong>Итого: {formatPrice(order.totalMinor)}</strong>
      {footer}
    </div>
  );
}

/** Правка своего заказа: контакты и количество. Цены остаются теми, что были при оформлении. */
function OrderEditor({ order, onSaved, onClose }: { order: Order; onSaved(order: Order): void; onClose(): void }) {
  const [customerName, setCustomerName] = useState(order.customerName);
  const [phone, setPhone] = useState(order.phone);
  const [address, setAddress] = useState(order.address);
  const [quantities, setQuantities] = useState<Record<number, number>>(() =>
    Object.fromEntries(order.items.map((it) => [it.id, it.quantity])),
  );
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const total = order.items.reduce((sum, it) => sum + it.priceMinor * quantities[it.id], 0);
  const empty = order.items.every((it) => quantities[it.id] === 0);

  function setQuantity(itemId: number, quantity: number) {
    if (Number.isInteger(quantity) && quantity >= 0) {
      setQuantities({ ...quantities, [itemId]: quantity });
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const items = order.items.map((it) => ({ id: it.id, quantity: quantities[it.id] }));
      onSaved(await api.updateOrder(order.id, { customerName, phone, address, items }));
    } catch (err) {
      setError(errorMessage(err));
      setBusy(false);
    }
  }

  return (
    <form className="card order form" onSubmit={handleSubmit}>
      <strong>
        Заказ №{order.id} <span className="muted">от {formatDate(order.createdAt)}</span>
      </strong>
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
      {order.items.map((it) => (
        <div key={it.id} className={quantities[it.id] === 0 ? "order-edit-item removed" : "order-edit-item"}>
          <span>
            {it.name} — {formatPrice(it.priceMinor)}
          </span>
          <input
            type="number"
            className="qty"
            aria-label={`Количество: ${it.name}`}
            min={0}
            value={quantities[it.id]}
            onChange={(e) => setQuantity(it.id, Number(e.target.value))}
          />
          {quantities[it.id] === 0 ? (
            <button type="button" className="link" onClick={() => setQuantity(it.id, it.quantity)}>
              Вернуть
            </button>
          ) : (
            <button type="button" className="link" onClick={() => setQuantity(it.id, 0)}>
              Убрать
            </button>
          )}
        </div>
      ))}
      <strong>Итого: {formatPrice(total)}</strong>
      {empty && <p className="muted">В заказе должен остаться хотя бы один товар. Если он не нужен — отмените заказ.</p>}
      {error && <p className="error">{error}</p>}
      <div className="row left">
        <button type="submit" disabled={busy || empty}>
          Сохранить
        </button>
        <button type="button" className="link" onClick={onClose}>
          Не менять
        </button>
      </div>
    </form>
  );
}
