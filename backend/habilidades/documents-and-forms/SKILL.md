---
name: documents-and-forms
description: Prepara y edita documentos, rellena formularios administrativos y extrae obligaciones de contratos. Úsala para PDF, archivos de Word, solicitudes y trámites de gobierno. Usa `writing-and-content` para sólo redacción.
---

# Documentos y formularios

Identifica el archivo de origen, el formato exigido, el destinatario y el uso final. Revisa la estructura del documento antes de editarlo. Para una solicitud, busca el formulario oficial vigente de la jurisdicción del usuario y su fecha de presentación. Un resultado de búsqueda puede enlazar a un formulario retirado.

Asigna cada campo pedido a un hecho verificado o a un documento. Conserva nombres, identificadores, fechas, unidades y la redacción legal exacta. Marca como desconocido los campos que no sepas. Una respuesta en blanco, un cero y «no aplica» pueden tener significados distintos. No inventes un requisito de elegibilidad ni elijas una declaración por suposición.

En formularios PDF, comprueba si los campos son interactivos o si la página es una imagen. Comprueba si la extracción de texto se salta una página escaneada. Conserva el original y trabaja sobre una copia. Una marca visual puede no activar el valor real de la casilla: lista los campos interactivos con pypdf, rellénalos por nombre de campo y después renderiza las páginas rellenadas para confirmar. Usa qpdf para reparar, unir o dividir, y Ghostscript para reducir un PDF hasta un límite de subida. LibreOffice abre archivos .doc, .odt y .rtf.

En contratos, extrae partes, fechas, honorarios, renovación, terminación y obligaciones con referencias de página. Distingue una cláusula contractual de su exigibilidad legal. Para las reglas legales usa fuentes oficiales vigentes; no emitas una conclusión jurídica a partir de una sola cláusula.

Antes de presentar, identifica si hace falta alguna firma, certificación, consentimiento o pago. Preparar el documento no autoriza presentarlo ni firmarlo por el usuario. No uses la firma de otra persona ni redactes una declaración jurada. Si el destino acepta subidas, comprueba las reglas de tamaño, formato y completitud.

Usa la guía principal de artefactos para revisar el archivo final. En un documento sensible al maquetado, renderiza y revisa las páginas afectadas: que el archivo se cree bien no prueba que la maquetación sirva. Completar la tarea necesita el archivo final revisado y, si se autorizó la presentación, el recibo o el código de solicitud. Mantén separados los estados de presentado y aprobado.

Para solicitudes de gobierno, visado o inmigración, lee [references/government-forms.md](references/government-forms.md).
