# Sincronizar catálogo y stock

Elige un sistema como **autoridad** por campo, no por sistema entero. El precio puede mandarlo
el ERP y el stock la tienda; si ambos escriben los dos, el último en pasar gana y el resultado
depende del orden de ejecución.

Antes de sincronizar, comprueba el mapeo: identificador de producto, de variante, de
almacén y de moneda. Un mapeo mal puesto no da error, da datos cruzados que nadie nota hasta
que un cliente recibe el producto equivocado.

Sincroniza por diferencia, no por volcado. Un volcado completo pisa lo que cambió mientras
corría. Usa la marca de tiempo del cambio en origen y compara antes de escribir.

Cuando dos registros no se corresponden claramente, **no los emparejes por parecido de nombre**.
Deja el registro sin sincronizar y cuéntalo. Una variante huérfana es un problema visible; una
variante mal casada vende el producto que no es.

Después de sincronizar, lee una muestra en destino y compara contra el origen. Informa de
cuántos registros cambiaron, cuántos se descartaron y por qué. Y di qué quedó pendiente: una
sincronización parcial se comunica, no se presenta como completa.
