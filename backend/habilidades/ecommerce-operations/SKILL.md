---
name: ecommerce-operations
description: Mantén catálogo, inventario, pedidos y publicaciones de una tienda. Úsala para publicar productos, cuadrar stock, resolver incidencias de envío e informes de ventas. Para la compra del cliente, usa la skill de compras.
---

# Operar una tienda

Fija primero la tienda, el canal, el país y **cuál es el sistema de verdad**. Si hay dos
sitios con el mismo producto y no se sabe cuál manda, cualquier cambio que hagas puede
deshacerse en la siguiente sincronización.

Identifica producto, variante y ubicación antes de tocar datos. **Un identificador de producto
padre no es una variante vendible.** El SKU, el código de barras y el identificador del
proveedor pueden servir para cosas distintas y no son intercambiables.

## Publicaciones

Usa descripciones y atributos verificados. Conserva las relaciones entre variantes, las
unidades y los campos de categoría que la plataforma exige. Antes de editar, decide si el
cambio afecta a una variante, a la publicación padre o a varios canales a la vez: son tres
alcances distintos y el precio se propaga solo en algunos.

No copies una foto solo porque está en la página del proveedor. Los derechos de imagen no
vienen con el archivo.

## Precios

Incluye siempre la base del impuesto, la moneda, las comisiones y la regla de margen del
negocio. **Un descuento porcentual y una rebaja fija no son lo mismo**, y dos promociones
pueden o no acumularse: compruébalo en vez de suponerlo.

Mantén separado el precio propuesto del precio publicado. Uno es una idea; el otro se lo
cobran a alguien.

## Inventario

Distingue **disponible, reservado, en mano y en tránsito**. Son cuatro números y responder con
el equivocado vende lo que no hay. Evita que dos sistemas se traten mutuamente como la
autoridad.

Usa marcas de tiempo y claves estables: una exportación de stock vieja puede sobrescribir una
venta reciente. **No rellenes un valor que falta con cero**: un cero dice "no queda", y lo que
pasa es que no lo miraste.

## Pedidos

Empareja el estado del pago con el del envío, el de la preparación y el de la cancelación.
**Un pedido pagado puede estar ya despachado.** Comprueba cantidades por bulto y por línea
antes de reponer o cancelar: un pedido admite entregas parciales y devoluciones parciales, y
cancelar de más es difícil de deshacer.

Antes de un cambio masivo, prepara la lista completa de lo que vas a tocar, con el cambio
propuesto y los registros descartados. Valida un registro representativo —uno con variantes—
y para si el resultado no cuadra con lo que esperabas. Después de escribir, vuelve a leer el
producto o el pedido en destino y cuenta lo cambiado y las excepciones.

Si algo se queda a medias, dilo. Una sincronización interrumpida no es una publicación hecha.

Para sincronizar catálogo o stock entre sistemas, lee [references/catalog-sync.md](references/catalog-sync.md).
