# Importaciones y sincronización

Identifica una única fuente de verdad para cada campo. Define qué registros se pueden crear, cuáles cambiar y cuáles quedarse igual. Los campos ausentes, vacíos y con valor nulo explícito pueden significar cosas distintas en el destino. No sobrescribas un campo del destino con un campo que no existe en el origen.

Usa claves estables y conserva un mapa de IDs de origen a destino. Un nombre legible es una clave débil. Revisa por separado los mapeos de uno a uno, de uno a muchos y de muchos a uno. Para actualizaciones incrementales, conserva el cursor de origen o la última versión consultada sólo después de que los cambios correspondientes tengan un resultado conocido.

Valida una muestra que contenga un registro nuevo, uno existente y un caso con valores ausentes. Comprueba los tipos de campo, las zonas horarias, los valores de las enumeraciones y el alcance de la cuenta. Una vista previa que pasa la validación de esquema puede apuntar a la cuenta equivocada.

Antes de más lotes, revisa el estado real en destino del lote terminado. Los límites de tasa y los errores no prueban que no se escribiera nada. Guarda los IDs completados y los IDs dudosos por separado; detente ante una diferencia sin explicación. No reintentes automáticamente una escritura dudosa. Genera un archivo útil de filas rechazadas sin tokens de acceso ni contenido privado más allá de los datos que el usuario eligió.
