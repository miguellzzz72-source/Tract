import { Notice } from './parts.jsx'

// Preview is what somebody has to know before trusting this server with a file.
export function Preview() {
  return (
    <Notice title="Versão de teste">
      <p>Pode ficar fora do ar, e não prometemos guardar o que você envia. Fique com os arquivos originais e apague nomes e CPF de clientes antes de enviar.</p>
    </Notice>
  )
}
