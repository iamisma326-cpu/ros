---
name: data-and-spreadsheets
description: Limpia tablas, concilia exportaciones, analiza datos y crea hojas de cálculo fiables o archivos de importación. Úsala para CSV, XLSX, informes, gráficos y transferencias de datos. Usa `business-finance` para decisiones contables.
---

# Datos y hojas de cálculo

Revisa el esquema, el delimitador, la codificación, los nombres de hoja, el número de filas y los formatos de fecha. Lee una muestra pequeña antes de elegir los tipos. Conserva los identificadores y los ceros iniciales como texto. Determina el locale antes de interpretar separadores decimales o fechas ambiguas.

Mantén los datos de origen sin cambios. Declara la clave de fila, la regla de duplicados, la cardinalidad de las uniones y el tratamiento de los valores ausentes. Una unión de muchos a muchos puede multiplicar el dinero o el número de eventos. Comprueba las claves sin pareja y los recuentos antes y después. No rellenes hechos que faltan con valores verosímiles.

Separa los datos crudos, las transformaciones y los resultados cuando el libro tenga que revisarse. Usa fórmulas donde el usuario espere recálculo. Una cadena de fórmula sin valor calculado puede aparecer vacía en otra aplicación. Comprueba cómo calcula el programa de destino el archivo final.

Concilia totales y unidades. Distingue el tiempo transcurrido de la hora del reloj, los porcentajes de los puntos y el saldo actual de la actividad del periodo. Etiqueta los ejes y los periodos de los gráficos. Una tendencia necesita cobertura comparable y un denominador constante.

Para importaciones o sincronizaciones, revisa el esquema de destino y una muestra de mapeo. Conserva los IDs de origen estables, valida los campos obligatorios y genera un archivo de filas rechazadas. Comprueba los registros que ya existen en el destino antes de escribir. Una append repetida puede duplicar los datos. Nunca trates una escritura fallida o interrumpida como segura para repetir.

Para un CSV exportado, evita que el texto de una celda no confiable se convierta en una fórmula en la hoja de cálculo que lo recibe. Aplica las reglas del destino sin cambiar el valor de origen. Comprueba el número final de filas, los totales por clave, las fórmulas y que la salida sea legible. Informa de las filas excluidas y de las diferencias sin explicación.

Para una importación o sincronización que escribe en otro sistema, lee [references/imports.md](references/imports.md).
