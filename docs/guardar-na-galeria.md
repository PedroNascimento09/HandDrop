# Guardar fotos no telemóvel — desenho e decisões

> **Historical design note (Portuguese).** Current behavior and guarantees are
> in [README.md](../README.md) and [SECURITY.md](../SECURITY.md). Where this
> document disagrees, those English documents win.

> Documento de desenho e decisões. A secção **Estado actual** separa o que já
> está implementado do que ainda depende de hardware físico ou de uma decisão
> de deployment. Data: 2026-11-28.

## 1. A promessa

Uma pessoa aponta a câmara ao QR, abre uma página no browser e consegue pôr as
fotos na galeria do telemóvel sem instalar uma app, sem conta e sem enviar nada
para a cloud.

O FotoShare é um binário local no PC. O QR aponta para o IP privado do PC na
mesma WiFi. Não há servidor para manter, certificado para renovar, telemetria
nem limite de utilização.

## 2. A restrição que manda em tudo

**Uma página web não escreve directamente na galeria.**

Não há API, permissão ou truque que faça uma página HTTP gravar no rolo da
câmara. O trabalho da interface é encurtar o gesto nativo que já existe:

| Sistema | Gesto | O que aparece |
|---|---|---|
| iPhone | Toque longo numa imagem inline | **Guardar nas Fotografias** / Save to Photos |
| Android | Toque longo numa imagem inline | **Transferir imagem** / Download image |
| Android | Um toque num `<a download>` | Ficheiro em Downloads; a galeria indexa em 1–2 segundos |
| iPhone | Um toque num `<a download>` | Ficheiro em **Ficheiros**; **não** vai para Fotografias |
| Ambos, com HTTPS | Share sheet nativa | Fotos / Galeria / Guardar imagens |

Consequências directas:

- No iPhone, um botão “Guardar na Galeria” que descarrega é uma armadilha: vai
  para Ficheiros. Para o rolo da câmara, a imagem tem de estar **inline** e o
  gesto tem de ser toque longo.
- No Android, um `<a download>` serve: o ficheiro vai para Downloads e o índice
  de media acrescenta-o à galeria. Não é preciso toque longo.
- O `Content-Disposition` da imagem tem de ser `inline`; `attachment` manda-a
  para Ficheiros no iPhone.
- O browser tem de receber uma imagem real e original. Um preview só é seguro
  se houver um passo explícito para abrir/descarregar o original.

## 3. Fluxo por número de fotos

### 1 foto

**iPhone**

- Mostrar a foto em tamanho real, inline, sem moldura que estorve o toque.
- Instrução por cima ou por baixo:
  - PT: **Toca sem soltar na foto → Guardar nas Fotografias**
  - EN: **Press and hold the photo → Save to Photos**
- Não mostrar um botão principal de download; ele só levaria a Ficheiros.

**Android**

- Mostrar a foto em tamanho real e um botão grande:
  - PT: **Guardar na Galeria**
  - EN: **Save to Gallery**
- O botão é um `<a download>` para o original. O ficheiro cai em Downloads e a
  galeria indexa-o em 1–2 segundos.
- Manter também a possibilidade de toque longo na imagem, como fallback.

### 2 a 4 fotos

**Objectivo:** a mesma grelha inline nos dois sistemas, com a acção adaptada.

- Grelha com as **2–4 imagens originais**, não miniaturas que o toque longo
  fosse guardar em vez do original.
- Texto:
  - PT: **Toca sem soltar em cada foto para guardar na galeria**
  - EN: **Press and hold each photo to save it to your gallery**
- iPhone: toque longo em cada imagem → **Guardar nas Fotografias**.
- Android: um botão **Guardar na Galeria** por baixo de cada foto (um toque
  descarrega o original); o toque longo continua a funcionar como alternativa.
- Abaixo da grelha, link discreto:
  - PT: **Ou descarregar tudo num ficheiro (.zip)**
  - EN: **Or download all as one .zip**
- O ZIP é a saída rápida, não o caminho principal para a galeria.

### 5 a 12 fotos — carrossel guiado (uma a uma)

O ZIP é o maior ponto de abandono para utilizadores comuns: muita gente não sabe
abrir Ficheiros, extrair um ZIP, seleccionar tudo e guardar. Para lotes pequenos,
o caminho principal deve ser um carrossel.

```
┌──────────────────────────┐
│        Foto 1 de 8       │
│  ┌────────────────────┐  │
│  │                    │  │
│  │   imagem original  │  │
│  │                    │  │
│  └────────────────────┘  │
│                          │
│  [ Guardar na Galeria ]  │  ← Android
│  Toca sem soltar…        │  ← iPhone
│                          │
│  [ ← Anterior ] [ Próxima → ] │
│                          │
│  Ou descarregar tudo (.zip) │
└──────────────────────────┘
```

- Só uma imagem original no ecrã de cada vez.
- Contador sempre visível: **Foto 1 de 8**.
- Avançar com **Próxima →**; swipe é opcional, mas desejável.
- iPhone: toque longo na foto actual → **Guardar nas Fotografias**.
- Android: botão **Guardar na Galeria** por baixo da foto actual; um toque.
- Fazer preload apenas da imagem seguinte, não das oito.
- O utilizador sente progresso real: 1/8, 2/8, 3/8…
- O ZIP continua disponível como escape, mas não é o botão principal.
- Para 5–12 fotos, o carrossel deve ser o modo por omissão; para 13+ passa a
  ser ZIP por omissão. O corte exacto é uma decisão de produto, não uma
  constante técnica.

### 13+ fotos (ou 15+/30+/40+) — ZIP com guia pós-download

Guardar 30 ou 50 fotos uma a uma cansa. O ZIP é obrigatório, mas não pode
terminar num “Download ready” genérico. A página muda para um guia visual de
três passos, adaptado ao sistema.

**iPhone**

1. Toca na seta de download na barra do Safari (ou abre a app **Ficheiros**).
2. Toca no ficheiro `fotoshare-N-photos.zip` para abrir a pasta.
3. Selecciona as fotos → **Partilhar** → **Guardar Imagens**.

Aviso explícito: no iPhone, o ZIP vai para Ficheiros e **não** para o rolo da
câmara sem estes passos.

**Android**

1. Abre a notificação de transferência concluída (ou a app **Files**).
2. Toca em **Extrair** no ficheiro `fotoshare-N-photos.zip`.
3. As fotos extraídas aparecem na galeria.

O guia deve aparecer imediatamente depois de o download ser preparado, não
escondido atrás de um link. O botão de retry continua visível.

### Regra de escolha

Para 5+ fotos, mostrar sempre as duas saídas, com pesos diferentes:

- **5–12:** principal **Guardar na Galeria (1 a 1)**; alternativa **Descarregar
  tudo (.zip)**.
- **13+:** principal **Descarregar N fotos (.zip)**; o carrossel pode continuar
  disponível como opção secundária.
- Nunca esconder o ZIP nem obrigar a abrir Ficheiros quando o carrossel resolve
  o problema em segundos.

## 4. Copy e honestidade

- A app actual está em inglês; as strings portuguesas acima são a intenção, não
  uma tradução já implementada.
- No iPhone, o menu do sistema diz **Save to Photos** (ou **Guardar nas
  Fotografias**); não prometer “Guardar na Galeria” para um botão de download.
- No Android, o menu de toque longo pode dizer **Download image** ou **Save
  image**, conforme Chrome/Samsung Internet. A copy deve aceitar as duas.
- **Nunca** dizer “Saved” ou “Guardado” antes de o sistema confirmar. Usar:
  - **Download ready** quando o ficheiro foi preparado;
  - **Shared** só depois de `navigator.share` resolver;
  - **One last step** quando as originais estão à vista para o gesto manual;
  - erro explícito quando nada foi preparado.
- Um download iniciado não é prova de que o ficheiro foi escrito. “Ready” é
  mais honesto do que “started”.

## 5. Memória e previews

Uma grelha de quatro fotos de 15 MB pode fazer o Safari recarregar a página por
excesso de memória. Mas usar `?preview=1` na grelha tem um problema: o toque
longo guarda **o que está no ecrã**, ou seja, a miniatura, não o original.

Decisões:

- **Nunca** usar só o preview como imagem que o utilizador vai guardar por toque
  longo. Se for preciso preview, tem de existir um passo explícito **Abrir
  original** / **Descarregar original**.
- Abordagem preferida: originais inline para 1–4 fotos, com um limite de
  memória. Acima de **24 MB** no total, trocar a grelha por um visualizador de
  **uma imagem de cada vez**, com aviso e Previous/Next. Ao avançar, limpar o
  `src` da imagem anterior para o browser libertar o decode.
- `loading="lazy"` ajuda, mas não garante memória: a lista vertical acaba por
  carregar tudo o que for visitado. O carrossel é mais previsível.
- O carrossel 5–12 pré-carrega **só a imagem seguinte**, e apenas quando o lote
  total cabe nos 24 MB. Acima desse limite não pré-carrega nada e limpa o `src`
  da imagem anterior a cada passo.
- Para Android com botão por foto, o botão descarrega o original directamente;
  a grelha pode usar previews sem comprometer a qualidade, desde que o botão
  seja o caminho principal.
- HEIC: o iPhone abre o original; o Chrome/Samsung Internet pode não o mostrar
  inline. Nesse caso, mostrar um preview JPEG com um aviso e um botão
  **Descarregar original**; não fingir que o preview é o original.
- O servidor já guarda os bytes originais e o ZIP usa método *store*. EXIF e
  metadata sobrevivem ao arquivo; a app de extracção é a variável restante.

## 6. “Modo turbo” com HTTPS (opcional)

Manter a verificação:

```js
if (window.isSecureContext && navigator.canShare({ files })) {
  // share sheet nativa: 1 toque para a galeria
}
```

- Não é preciso configurar HTTPS para a app funcionar.
- O FotoShare não suporta reverse proxies: qualquer cabeçalho
  `Forwarded`/`X-Forwarded-For`/`X-Real-IP` faz o pedido deixar de ser local e
  as rotas locais recusam-no. Para obter um contexto seguro, usa uma rede
  overlay privada (por exemplo Tailscale) que preserve o endereço de origem,
  não um proxy que reescreva esses cabeçalhos.
- A decisão de share tem de ser tomada **depois** de obter os ficheiros e
  confirmar `canShare({files})`; nunca anunciar share antes disso.
- Sem HTTPS, o modo HTTP (inline + toque longo + ZIP) é o caminho normal.
- Não incluir certificados, domínios ou contas no projecto. Um domínio público
  a apontar para um IP privado só faz sentido com DNS e certificado próprios;
  isso é uma opção de deployment, não um requisito.

## 7. Sessão e token

Objectivo: cada arranque do programa gera um código aleatório novo; o QR aponta
para o PC local; nada depende de um serviço externo.

Ponto a decidir (o código actual e a ideia original não dizem o mesmo):

- O código actual usa links de drop com **5 minutos** (`drop_minutes`), o que é
  uma protecção de segurança e evita links eternos no histórico.
- A ideia “o QR nunca expira” deve ser entendida como **não expira por
  subscrição/cloud**, não necessariamente como “o link fica válido para sempre”.
- Se se quiser um link estável enquanto o programa estiver aberto, é preciso
  separar a sessão (`/` ou `/phone`) do drop descartável (`/d/<token>`). Não
  aumentar o TTL do drop sem pensar em quem tem o link.
- Ao fechar o programa, a sessão e os ficheiros temporários devem morrer.

## 8. Telemóvel → PC

O caminho inverso deve ser igualmente simples:

- Um único botão grande:
  - PT: **Escolher fotos ou vídeos para enviar para o PC**
  - EN: **Choose photos or videos to send to the PC**
- `<input type="file" multiple accept="image/*,video/*">`.
- Streaming directo para uma pasta `FotoShare` em Downloads/Ambiente de
  Trabalho; não carregar o lote inteiro para memória.
- O PC mostra **Save** / **Discard** e o destinatário escolhe a pasta.
- A página `/phone` permite o segundo envio sem novo QR, depois de o telefone
  ter sido emparelhado uma vez.

## 9. Estado actual do código

Já implementado:

- **iPhone, 1 foto:** imagem original inline, botão **Show photo** e instrução
  de toque longo → **Save to Photos**; **Download photo instead** como saída
  secundária.
- **Android, 1 foto:** botão grande **Save to Gallery** (um toque descarrega o
  original), com o original inline no ecrã e o toque longo como alternativa.
- **iOS e Android, 2–4 imagens:** grelha de **originais** inline. No iOS o
  caminho é o toque longo; no Android há um botão **Save to Gallery** por baixo
  de cada foto. O botão secundário **Download all (.zip)** continua disponível.
- **5–12 imagens:** carrossel guiado com uma original de cada vez, contador
  **Photo N of M**, Previous/Next, pré-carregamento só da seguinte e botão ZIP
  secundário. No Android, **Save to Gallery** por baixo da foto actual; no iOS,
  a instrução de toque longo.
- **13+ imagens:** um único ZIP por omissão e, logo depois do download, um guia
  de três passos adaptado a iPhone (Safari/Ficheiros → Share → Save Images) e
  Android (Files → Extract → galeria), com o nome real do arquivo e o retry
  visível.
- Acima de **24 MB**: visualizador de uma imagem de cada vez, com aviso e
  Previous/Next, mesmo dentro da grelha 2–4. As imagens continuam a ser as
  originais.
- ZIP gerado no browser para lotes pequenos, com CRC32 e método *store*;
  fallback para o `/zip` do servidor; lotes grandes usam o servidor.
- `canShare({files})` avaliado **depois** de obter os ficheiros e antes de
  anunciar share; fallback para ZIP. Sem HTTPS, o caminho normal é inline +
  toque longo/botão + ZIP.
- Resultado honesto: **Download ready**, **Shared**, **One last step** ou erro;
  link de retry. A app nunca diz “Saved” antes de o sistema confirmar.
- **Testes actualizados:** 251 checks em Chromium, Firefox e WebKit (com
  user agents Android e iOS), incluindo 1/3/5/12/13 fotos, botões por foto,
  carrossel, guia 13+, ZIP, share e o caso de memória 2 × 13 MB — todos verdes.
  Os sete estados novos foram medidos em 70 combinações (5 larguras × 2 temas)
  sem overflow, clipping, alvos pequenos ou imagens cortadas. A auditoria
  completa de 1182 medições é anterior a esta alteração.

Ainda não implementado / a decidir:

- Teste em iPhone/Android físicos: HEIC, menu “Save to Photos” / “Download
  image”, extracção do ZIP e preservação de EXIF.
- HTTPS por rede overlay privada para o “modo turbo” da share sheet; um
  reverse proxy TLS não é suportado. O modo HTTP é o caminho normal e não exige
  domínio nem certificado.
- Decidir se o link de drop deve ser estável enquanto o programa está aberto.
  Hoje o QR/drop expira em 5 minutos (`drop_minutes`) e a página já aberta tem
  uma janela de graça; aumentar o TTL sem separar sessão de drop não é grátis.
- Carrossel como opção secundária para 13+ (o ZIP com guia é o caminho actual);
  não é necessário para cumprir o desenho, mas pode ser avaliado com hardware
  real.

## 10. Checklist de hardware

Quando houver um iPhone e um Android reais:

1. **iPhone, HEIC:** abrir o link, ver a original inline, toque longo →
   **Guardar nas Fotografias**, confirmar que a foto aparece no rolo com a
   orientação e a data originais.
2. **iPhone, 5–12 fotos:** percorrer o carrossel com Previous/Next, guardar uma
   original por toque longo e confirmar que o contador e a foto actual mudam
   juntos; depois experimentar **Download all (.zip)**.
3. **iPhone, 13+ fotos:** descarregar o ZIP, seguir o guia de três passos no
   Safari/Ficheiros, seleccionar → Partilhar → Guardar Imagens e confirmar EXIF.
4. **Android, Chrome:** 1 foto com **Save to Gallery**; confirmar Downloads e
   indexação na galeria em 1–2 segundos.
5. **Android, Samsung Internet:** 2–4 fotos, botão por foto e toque longo;
   confirmar o texto do menu e a indexação.
6. **Android, 5–12 fotos:** botão **Save to Gallery** da foto actual, Next e
   confirmar que cada download guarda a foto certa.
7. **Android, 13+ fotos:** abrir em Files by Google, extrair seguindo o guia e
   confirmar EXIF e indexação.
8. **Falhas:** bloquear o download, cancelar a share sheet, desligar a WiFi a
   meio do ZIP; confirmar que a mensagem final não mente.

## 11. Não-objectivos

- Não haver servidor central, conta, telemetria ou cloud.
- Não exigir HTTPS para o fluxo normal.
- Não prometer gravação automática na galeria.
- Não usar um ZIP como único caminho para 5–12 fotos se o carrossel resolver.
- Não mostrar previews como se fossem os originais que o utilizador vai guardar.
