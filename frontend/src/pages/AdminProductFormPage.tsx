import { useEffect, useState, type FormEvent } from "react";
import { useNavigate, useParams } from "react-router-dom";
import {
  api,
  errorMessage,
  isNotFound,
  labelColors,
  MAX_PRODUCT_IMAGES,
  type LabelColor,
  type ProductImage,
} from "../api";
import { NotFoundPage } from "./NotFoundPage";
import { minorToInput, parsePrice } from "../format";
import { useLoad } from "../useLoad";

const MAX_IMAGE_BYTES = 5 * 1024 * 1024;

/** Создание товара (/admin/products/new) и редактирование (/admin/products/:id). */
export function AdminProductFormPage() {
  const params = useParams();
  const id = params.id ?? null;
  const navigate = useNavigate();

  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [price, setPrice] = useState("");
  const [salePrice, setSalePrice] = useState("");
  const [stock, setStock] = useState("0");
  const [active, setActive] = useState(true);
  const [categoryId, setCategoryId] = useState<number | null>(null);
  const [label, setLabel] = useState("");
  const [labelColor, setLabelColor] = useState<LabelColor>("green");
  const { data: categories } = useLoad(() => api.categories(), []);
  const [images, setImages] = useState<ProductImage[]>([]);
  const [files, setFiles] = useState<File[]>([]);
  const [loading, setLoading] = useState(id !== null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notFound, setNotFound] = useState(false);

  useEffect(() => {
    if (id === null) return;
    api.admin
      .product(id)
      .then((p) => {
        setName(p.name);
        setDescription(p.description);
        setPrice(minorToInput(p.priceMinor));
        setSalePrice(p.salePriceMinor > 0 ? minorToInput(p.salePriceMinor) : "");
        setStock(String(p.stock));
        setActive(p.active);
        setCategoryId(p.categoryId);
        setLabel(p.label);
        setLabelColor(p.labelColor || "green");
        setImages(p.images);
        setLoading(false);
      })
      .catch((err) => {
        setError(errorMessage(err));
        setNotFound(isNotFound(err));
      });
  }, [id]);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const priceMinor = parsePrice(price);
    if (priceMinor === null) {
      setError("Цена должна быть числом в тенге, например 1500");
      return;
    }
    // Пустое поле или 0 — скидки нет.
    const salePriceMinor = salePrice.trim() === "" ? 0 : parsePrice(salePrice);
    if (salePriceMinor === null) {
      setError("Цена со скидкой должна быть числом в тенге, например 1200");
      return;
    }
    if (salePriceMinor >= priceMinor && salePriceMinor > 0) {
      setError("Цена со скидкой должна быть меньше обычной цены");
      return;
    }
    const tooBig = files.find((f) => f.size > MAX_IMAGE_BYTES);
    if (tooBig) {
      setError(`Фото «${tooBig.name}» больше 5 МБ`);
      return;
    }
    if (images.length + files.length > MAX_PRODUCT_IMAGES) {
      setError(`У товара может быть не больше ${MAX_PRODUCT_IMAGES} фото`);
      return;
    }
    setBusy(true);
    setError(null);
    const input = { name, description, priceMinor, salePriceMinor, stock: Number(stock), active, categoryId, label, labelColor };
    let savedId = id;
    try {
      const saved = id === null ? await api.admin.createProduct(input) : await api.admin.updateProduct(id, input);
      savedId = saved.id;
      // По одному и по порядку: так фото встают в галерею в том порядке, в каком выбраны.
      for (const file of files) {
        await api.admin.uploadImage(saved.id, file);
      }
      navigate("/admin/products");
    } catch (err) {
      setBusy(false);
      if (id === null && savedId !== null) {
        // Товар создан, не загрузились только фото: открываем его на редактирование,
        // чтобы повторная отправка не создала дубль.
        navigate(`/admin/products/${savedId}`, { replace: true });
        setError(`Товар сохранён, но не все фото загрузились: ${errorMessage(err)}`);
        return;
      }
      setError(errorMessage(err));
    }
  }

  // Фото сохранённого товара меняются сразу, не дожидаясь кнопки «Сохранить».
  async function changeImages(action: (productId: string) => Promise<{ images: ProductImage[] }>) {
    if (id === null) return;
    setError(null);
    try {
      setImages((await action(id)).images);
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  if (notFound) {
    return <NotFoundPage />;
  }
  if (loading) {
    return error ? <p className="error">{error}</p> : <p className="muted">Загрузка…</p>;
  }

  return (
    <form className="card form narrow" onSubmit={handleSubmit}>
      <h1>{id === null ? "Новый товар" : "Редактирование товара"}</h1>
      <label>
        Название
        <input value={name} onChange={(e) => setName(e.target.value)} required maxLength={200} />
      </label>
      <label>
        Описание
        <textarea value={description} onChange={(e) => setDescription(e.target.value)} rows={5} maxLength={5000} />
      </label>
      <label>
        Категория
        <select value={categoryId ?? ""} onChange={(e) => setCategoryId(e.target.value === "" ? null : Number(e.target.value))}>
          <option value="">Без категории</option>
          {categories?.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </select>
      </label>
      <label>
        Лейбл на карточке (необязательно)
        <input
          value={label}
          onChange={(e) => setLabel(e.target.value)}
          maxLength={30}
          placeholder="Например: Последний товар"
        />
      </label>
      {label.trim() !== "" && (
        <label>
          Цвет лейбла
          <select value={labelColor} onChange={(e) => setLabelColor(e.target.value as LabelColor)}>
            {Object.entries(labelColors).map(([value, title]) => (
              <option key={value} value={value}>
                {title}
              </option>
            ))}
          </select>
          <span>
            <span className={`product-label static ${labelColor}`}>{label.trim()}</span>
          </span>
        </label>
      )}
      <label>
        Цена, ₸
        <input value={price} onChange={(e) => setPrice(e.target.value)} required inputMode="decimal" placeholder="1500" />
      </label>
      <label>
        Цена со скидкой, ₸ (необязательно)
        <input
          value={salePrice}
          onChange={(e) => setSalePrice(e.target.value)}
          inputMode="decimal"
          placeholder="Оставьте пустым, если скидки нет"
        />
      </label>
      <label>
        Остаток на складе
        <input type="number" value={stock} onChange={(e) => setStock(e.target.value)} required min={0} step={1} />
      </label>
      <label className="checkbox">
        <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} />
        Показывать в каталоге
      </label>
      {images.length > 0 && (
        <div className="image-list">
          {images.map((img, i) => (
            <div key={img.id} className="image-item">
              <img src={img.url} alt={`Фото ${i + 1}`} />
              {i === 0 ? (
                <span className="muted">Главное</span>
              ) : (
                <button type="button" className="link" onClick={() => changeImages((pid) => api.admin.setMainImage(pid, img.id))}>
                  Сделать главным
                </button>
              )}
              <button
                type="button"
                className="link danger"
                onClick={() => {
                  if (confirm("Удалить это фото?")) {
                    void changeImages((pid) => api.admin.deleteImage(pid, img.id));
                  }
                }}
              >
                Удалить
              </button>
            </div>
          ))}
        </div>
      )}
      <label>
        {images.length > 0 ? "Добавить фото" : "Фото"} (JPEG, PNG или WebP, до 5 МБ каждое, всего до {MAX_PRODUCT_IMAGES})
        <input
          type="file"
          multiple
          accept="image/jpeg,image/png,image/webp"
          onChange={(e) => setFiles(Array.from(e.target.files ?? []))}
        />
      </label>
      {error && <p className="error">{error}</p>}
      <div className="row left">
        <button type="submit" disabled={busy}>
          Сохранить
        </button>
        <button type="button" className="link" onClick={() => navigate("/admin/products")}>
          Отмена
        </button>
      </div>
    </form>
  );
}
