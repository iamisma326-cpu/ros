import { formatNumber } from './date-format';

// money formatea un importe en unidades (no en centavos) con su moneda.
//
// La moneda es un parametro y no una constante: los costes de Ros son en dolares,
// pero las ventas son en soles. Un formateador que decide la moneda por su cuenta
// convierte "S/ 2,500" en "$ 2,500" y el dueno firma un numero que no existe.
export function money(value: number, currency = 'USD') {
  const tiny = value > 0 && value < 0.01;
  const amount = formatNumber(tiny ? 0.01 : value, {
    style: 'currency',
    currency,
    currencyDisplay: 'narrowSymbol',
    minimumFractionDigits: Number.isInteger(value) && value >= 1 ? 0 : 2,
  });
  return tiny ? `<${amount}` : amount;
}
