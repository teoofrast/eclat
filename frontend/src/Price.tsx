import { finalPriceMinor, type Product } from "./api";
import { formatPrice } from "./format";

/** Цена товара; при скидке — новая цена, зачёркнутая старая и процент. */
export function Price({ product }: { product: Product }) {
  if (product.salePriceMinor === 0) {
    return <>{formatPrice(product.priceMinor)}</>;
  }
  const percent = Math.round((1 - product.salePriceMinor / product.priceMinor) * 100);
  return (
    <span className="sale">
      <span className="sale-new">{formatPrice(finalPriceMinor(product))}</span>
      <s>{formatPrice(product.priceMinor)}</s>
      {percent > 0 && <span className="sale-percent">−{percent}%</span>}
    </span>
  );
}
