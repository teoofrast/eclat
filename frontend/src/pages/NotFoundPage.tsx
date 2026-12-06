import { Link } from "react-router-dom";

/**
 * Страница «не найдено». Её же видят те, кому раздел недоступен:
 * по ответу нельзя понять, существует ли страница.
 */
export function NotFoundPage() {
  return (
    <div className="not-found">
      <p className="not-found-code" aria-label="404">
        4<span className="not-found-bead" aria-hidden="true" />4
      </p>
      <h1>Эта бусина укатилась</h1>
      <p className="muted">
        Мы искали под диваном, в шкатулке и даже в кармане пальто — такой страницы нигде нет. Зато в каталоге всё на
        своих местах.
      </p>
      <Link to="/catalog" className="button">
        В каталог
      </Link>
    </div>
  );
}
