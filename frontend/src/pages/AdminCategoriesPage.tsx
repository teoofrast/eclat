import { useState, type FormEvent } from "react";
import { api, errorMessage, type Category } from "../api";
import { useLoad } from "../useLoad";

export function AdminCategoriesPage() {
  const { data: categories, error: loadError, reload } = useLoad(() => api.categories(), []);
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);

  async function run(action: () => Promise<unknown>) {
    setError(null);
    try {
      await action();
      reload();
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  async function handleAdd(e: FormEvent) {
    e.preventDefault();
    await run(async () => {
      await api.admin.createCategory(name);
      setName("");
    });
  }

  function rename(category: Category) {
    const next = prompt("Новое название категории", category.name)?.trim();
    if (next && next !== category.name) {
      void run(() => api.admin.renameCategory(category.id, next));
    }
  }

  function remove(category: Category) {
    if (confirm(`Удалить категорию «${category.name}»? Её товары останутся в каталоге без категории.`)) {
      void run(() => api.admin.deleteCategory(category.id));
    }
  }

  return (
    <>
      <h1>Категории</h1>
      <form className="row left" onSubmit={handleAdd}>
        <input
          className="search"
          placeholder="Название новой категории"
          aria-label="Название новой категории"
          value={name}
          onChange={(e) => setName(e.target.value)}
          required
          maxLength={60}
        />
        <button type="submit">Добавить</button>
      </form>
      {(loadError || error) && <p className="error">{loadError || error}</p>}
      {categories && categories.length === 0 && (
        <p className="empty">Категорий пока нет. Добавьте первую — она появится в меню на главной и в каталоге.</p>
      )}
      {categories && categories.length > 0 && (
        <table>
          <thead>
            <tr>
              <th>Название</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {categories.map((c) => (
              <tr key={c.id}>
                <td>{c.name}</td>
                <td>
                  <div className="row-actions">
                    <button className="link" onClick={() => rename(c)}>
                      Переименовать
                    </button>
                    <button className="link danger" onClick={() => remove(c)}>
                      Удалить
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
