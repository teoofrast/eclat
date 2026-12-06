import { useState } from "react";
import { api, errorMessage, type Order, type OrderStatus } from "../api";
import { orderStatusLabels } from "../format";
import { useLoad } from "../useLoad";
import { OrderCard } from "./OrdersPage";

const statuses = Object.keys(orderStatusLabels) as OrderStatus[];

export function AdminOrdersPage() {
  const { data: orders, error: loadError, setData } = useLoad(() => api.admin.orders(), []);
  const [error, setError] = useState<string | null>(null);

  async function changeStatus(order: Order, status: OrderStatus) {
    if (status === "cancelled" && !confirm(`Отменить заказ №${order.id}? Товары вернутся на склад, отмену нельзя откатить.`)) {
      return;
    }
    setError(null);
    try {
      const updated = await api.admin.setOrderStatus(order.id, status);
      setData((orders ?? []).map((o) => (o.id === updated.id ? updated : o)));
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  async function remove(order: Order) {
    const stockNote = order.status === "new" ? " Забронированные товары вернутся на склад." : "";
    if (!confirm(`Удалить заказ №${order.id} навсегда?${stockNote} Восстановить его будет нельзя.`)) {
      return;
    }
    setError(null);
    try {
      await api.admin.deleteOrder(order.id);
      setData((orders ?? []).filter((o) => o.id !== order.id));
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  return (
    <>
      <h1>Заказы</h1>
      {(loadError || error) && <p className="error">{loadError || error}</p>}
      {orders && orders.length === 0 && <p className="empty">Заказов пока нет.</p>}
      {orders?.map((o) => (
        <OrderCard
          key={o.id}
          order={o}
          footer={
            <div className="row-actions">
              <button className="link danger" onClick={() => remove(o)}>
                Удалить навсегда
              </button>
            </div>
          }
        >
          <select
            value={o.status}
            disabled={o.status === "cancelled"}
            onChange={(e) => changeStatus(o, e.target.value as OrderStatus)}
          >
            {statuses.map((s) => (
              <option key={s} value={s}>
                {orderStatusLabels[s]}
              </option>
            ))}
          </select>
        </OrderCard>
      ))}
    </>
  );
}
