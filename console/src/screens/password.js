// The same rule the server applies: 12 characters at least, 72 bytes at most.
export function passwordProblem(password) {
  const size = [...password].length
  if (size === 0) return 'Escolha uma senha de pelo menos 12 caracteres.'
  if (size < 12) return `Senha curta: tem ${size} de 12 caracteres.`
  if (new TextEncoder().encode(password).length > 72) return 'Longa demais: o limite é 72, e letras com acento contam em dobro.'
  return ''
}
