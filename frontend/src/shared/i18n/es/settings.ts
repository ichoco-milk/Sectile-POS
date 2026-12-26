export const settings = {
  title: 'Configuración',
  language: 'Idioma',
  theme: 'Tema',
  themes: { light: 'Claro', dark: 'Oscuro' },
  developerMode: 'Modo desarrollador',
  on: 'Activado',
  off: 'Desactivado',
  backup: 'Copia de seguridad',
  logs: 'Logs',
  addExamples: 'Agregar ejemplos',
  addExamplesQuestion: (count: number) => `¿Agregar ${count} productos de ejemplo?`,
  addExamplesWarning: 'Se mezclan con los tuyos. Después podés borrarlos todos juntos.',
  addExamplesConfirm: 'Agregar',
  deleteExamples: 'Borrar ejemplos',
  deleteExamplesQuestion: '¿Borrar los productos de ejemplo?',
  deleteExamplesWarning:
    'También se borran las ventas hechas solo con ejemplos. Tus productos quedan, y también los ejemplos que hayas editado. No se puede deshacer.',
}
