export type Role = "customer" | "admin";

export interface User {
  id: number;
  email: string;
  role: Role;
}

export interface Category {
  id: number;
  name: string;
}

/** Цвета лейбла товара: имена из палитры сайта. */
export const labelColors = { green: "Зелёный", gold: "Золотой", red: "Красный", dark: "Тёмный" } as const;
export type LabelColor = keyof typeof labelColors;

export interface Product {
  /** Случайный публичный идентификатор; числовой id из базы сервер не отдаёт. */
  id: string;
  name: string;
  description: string;
  /** Цена в тиынах (1 тенге = 100 тиынов). */
  priceMinor: number;
  /** Цена со скидкой в тиынах; 0 — скидки нет. */
  salePriceMinor: number;
  stock: number;
  /** Главное фото; пустая строка, если фото нет. */
  imageUrl: string;
  active: boolean;
  /** Категория товара; null — без категории. */
  categoryId: number | null;
  /** Цветной лейбл на карточке («Последний товар»); пустая строка — лейбла нет. */
  label: string;
  /** Цвет лейбла; пустая строка, когда лейбла нет. */
  labelColor: LabelColor | "";
  /** Не null у мягко удалённых товаров (видны только в админке). */
  deletedAt: string | null;
  createdAt: string;
}

export interface ProductImage {
  id: number;
  url: string;
}

/** Товар со всеми фото: так сервер отдаёт его по одному. В списках и корзине — только главное фото (imageUrl). */
export interface ProductDetail extends Product {
  /** Фото по порядку; первое — главное. */
  images: ProductImage[];
}

/** Сколько фото может быть у товара. */
export const MAX_PRODUCT_IMAGES = 10;

/** Цена, по которой товар продаётся сейчас (с учётом скидки). */
export function finalPriceMinor(p: Product): number {
  return p.salePriceMinor > 0 ? p.salePriceMinor : p.priceMinor;
}

export interface ProductInput {
  name: string;
  description: string;
  priceMinor: number;
  /** Цена со скидкой в тиынах; 0 — скидки нет. */
  salePriceMinor: number;
  stock: number;
  active: boolean;
  /** null — без категории. */
  categoryId: number | null;
  /** Пустая строка — без лейбла. */
  label: string;
  labelColor: LabelColor | "";
}

/** Товар в списке админки. */
export interface AdminProduct extends Product {
  /** Сколько штук лежит в неоплаченных заказах (уже списано с остатка). */
  reserved: number;
}

export interface ProductPage {
  items: Product[];
  total: number;
}

export interface CartItem {
  product: Product;
  quantity: number;
}

export interface Cart {
  items: CartItem[];
  totalMinor: number;
}

export type OrderStatus = "new" | "paid" | "shipped" | "completed" | "cancelled";

export interface OrderItem {
  id: number;
  name: string;
  priceMinor: number;
  quantity: number;
}

export interface Order {
  id: number;
  userId: number;
  status: OrderStatus;
  /** Покупатель ещё может изменить или отменить заказ (пока он «Новый»). */
  editable: boolean;
  totalMinor: number;
  customerName: string;
  phone: string;
  address: string;
  items: OrderItem[];
  createdAt: string;
}

export interface CheckoutInput {
  customerName: string;
  phone: string;
  /** Необязателен: пустая строка, если покупатель его не указал. */
  address: string;
}

/** Правка заказа покупателем; quantity 0 убирает позицию. */
export interface OrderUpdateInput extends CheckoutInput {
  items: { id: number; quantity: number }[];
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
  }
}

async function request<T>(method: string, path: string, body?: unknown, headers: Record<string, string> = {}): Promise<T> {
  const init: RequestInit = { method, credentials: "same-origin", headers };
  if (body instanceof FormData) {
    init.body = body;
  } else if (body !== undefined) {
    init.headers = { ...headers, "Content-Type": "application/json" };
    init.body = JSON.stringify(body);
  }

  let res: Response;
  try {
    res = await fetch(path, init);
  } catch {
    throw new ApiError(0, "network", "Нет связи с сервером");
  }
  if (res.status === 204) {
    return undefined as T;
  }
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiError(
      res.status,
      data?.error?.code ?? "unknown",
      data?.error?.message ?? `Ошибка сервера (${res.status})`,
    );
  }
  return data as T;
}

export const api = {
  me: () => request<User>("GET", "/api/auth/me"),
  login: (email: string, password: string) => request<User>("POST", "/api/auth/login", { email, password }),
  register: (email: string, password: string) => request<User>("POST", "/api/auth/register", { email, password }),
  logout: () => request<void>("POST", "/api/auth/logout"),

  /** categoryId null — товары всех категорий. */
  products: (q = "", categoryId: number | null = null) =>
    request<ProductPage>(
      "GET",
      `/api/products?limit=100&q=${encodeURIComponent(q)}${categoryId === null ? "" : `&category=${categoryId}`}`,
    ),
  categories: () => request<Category[]>("GET", "/api/categories"),
  product: (id: string) => request<ProductDetail>("GET", `/api/products/${id}`),

  cart: () => request<Cart>("GET", "/api/cart"),
  setCartItem: (productId: string, quantity: number) =>
    request<Cart>("PUT", `/api/cart/items/${productId}`, { quantity }),
  removeCartItem: (productId: string) => request<Cart>("DELETE", `/api/cart/items/${productId}`),

  /** Повтор с тем же idempotencyKey вернёт уже созданный заказ, а не создаст второй. */
  checkout: (input: CheckoutInput, idempotencyKey: string) =>
    request<Order>("POST", "/api/orders", input, { "Idempotency-Key": idempotencyKey }),
  orders: () => request<Order[]>("GET", "/api/orders"),
  updateOrder: (id: number, input: OrderUpdateInput) => request<Order>("PATCH", `/api/orders/${id}`, input),
  cancelOrder: (id: number) => request<Order>("POST", `/api/orders/${id}/cancel`),

  admin: {
    products: () => request<{ items: AdminProduct[]; total: number }>("GET", "/api/admin/products?limit=100"),
    product: (id: string) => request<ProductDetail>("GET", `/api/admin/products/${id}`),
    createProduct: (input: ProductInput) => request<Product>("POST", "/api/admin/products", input),
    updateProduct: (id: string, input: ProductInput) => request<Product>("PUT", `/api/admin/products/${id}`, input),
    /** Мягкое удаление: товар скрывается из каталога, его можно восстановить. */
    trashProduct: (id: string) => request<void>("DELETE", `/api/admin/products/${id}`),
    restoreProduct: (id: string) => request<void>("POST", `/api/admin/products/${id}/restore`),
    deleteProductPermanently: (id: string) => request<void>("DELETE", `/api/admin/products/${id}/permanent`),
    /** Добавляет фото в конец галереи; первое фото товара становится главным. */
    uploadImage: (id: string, file: File) => {
      const form = new FormData();
      form.append("image", file);
      return request<ProductDetail>("POST", `/api/admin/products/${id}/images`, form);
    },
    deleteImage: (id: string, imageId: number) =>
      request<ProductDetail>("DELETE", `/api/admin/products/${id}/images/${imageId}`),
    /** Главное фото показывается в каталоге и первым в галерее. */
    setMainImage: (id: string, imageId: number) =>
      request<ProductDetail>("POST", `/api/admin/products/${id}/images/${imageId}/main`),
    createCategory: (name: string) => request<Category>("POST", "/api/admin/categories", { name }),
    renameCategory: (id: number, name: string) => request<Category>("PUT", `/api/admin/categories/${id}`, { name }),
    /** Товары категории остаются в каталоге без категории. */
    deleteCategory: (id: number) => request<void>("DELETE", `/api/admin/categories/${id}`),
    orders: () => request<Order[]>("GET", "/api/admin/orders"),
    /** Стирает заказ безвозвратно; бронь нового заказа возвращается на склад. */
    deleteOrder: (id: number) => request<void>("DELETE", `/api/admin/orders/${id}`),
    setOrderStatus: (id: number, status: OrderStatus) =>
      request<Order>("PATCH", `/api/admin/orders/${id}`, { status }),
  },
};

/** Случайный ключ идемпотентности. getRandomValues, в отличие от randomUUID, работает и без HTTPS. */
export function newIdempotencyKey(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}

/** Сервер ответил 404: такого товара или страницы нет. */
export function isNotFound(err: unknown): boolean {
  return err instanceof ApiError && err.status === 404;
}

export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : "Неизвестная ошибка";
}
