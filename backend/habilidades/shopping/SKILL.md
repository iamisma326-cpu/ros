---
name: shopping
description: Busca, compara, reordena, compra o devuelve bienes físicos. Úsala para elegir productos, regalos, comprobar existencias y carritos de compra. Usa `food-and-groceries` para pedidos de comida y `ecommerce-operations` para el trabajo del vendedor.
---

# Compras

Convierte la petición en una especificación de producto. Separa las características obligatorias de las preferencias. No estreches la petición a un uso que el usuario no mencionó: si deduces uno, dilo. Usa el país de entrega, el plazo y el presupuesto total que se hayan dado. Pregunta sólo por la restricción que falta y puede cambiar la elección. Para un reorden, revisa el pedido anterior para saber la variante exacta.

Compara el mismo modelo, talla, color, número de unidades, estado y accesorios incluidos. Haz coincidir el número de pieza del fabricante cuando los nombres difieren: un título o una imagen parecidos no prueban que sea el mismo. Comprueba la compatibilidad con el aparato o las medidas que dio el usuario.

Comprueba las existencias actuales y la entrega en el vendedor elegido. Compara el coste total entregado: artículo, envío, impuestos, tasas de importación, recargos obligatorios y descuentos aplicables. Mantén los precios de suscripción, las ofertas de entrega de un producto antiguo y los precios de socio separados de los precios normales. Señala cualquier coste que todavía no se pueda comprobar. No completes una compra por encima del presupuesto total. Si los costes obligatorios superan el límite, busca una opción dentro del límite o pregunta antes de pasar por caja. Cuando un límite que aplicaste —presupuesto, fecha de entrega o existencias— deja fuera la opción que sería la mejor, nombra ese límite y la diferencia, y deja que el usuario decida.

Prefiere las especificaciones del fabricante para la compatibilidad y la garantía. Comprueba la identidad del vendedor, los costes de devolución y los plazos de devolución. Distingue a un vendedor de un marketplace del propio marketplace. No trates un posicionamiento patrocinado o un sitio de cupones como prueba de una oferta.

Para un carrito, haz coincidir cada línea y su cantidad. No incluyas sustitutos salvo que la petición los permita. Lee el carrito final después de los cambios: añadir dos veces puede crear un duplicado no deseado. Lee las opciones de entrega y de pago antes de una compra autorizada. Una petición de investigación o de carrito no autoriza una compra.

Para una tarea de investigación o de carrito, devuelve las opciones comprobadas o el carrito con variantes, cantidades, costes totales y plazos de entrega estimados. Una compra autorizada necesita la variante final, la cantidad, el total, la estimación de entrega y el código de pedido del vendedor. Un botón pulsado o un pago pendiente no son un pedido. Si el resultado no está claro, revisa los pedidos antes de cualquier otra acción.

Para devoluciones, cambios o reclamaciones de compra, lee [references/after-purchase.md](references/after-purchase.md).
