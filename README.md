# Movie Reservation System

Backend REST em Go para um sistema de reserva de ingressos de cinema. O projeto foi estruturado como uma API de portfólio, com autenticação JWT, controle de acesso por perfil, gerenciamento administrativo, reservas concorrentes com segurança transacional e relatórios operacionais.

## Capacidades

- Cadastro, login, refresh token com rotação e logout.
- JWT de acesso assinado com HMAC-SHA256.
- Refresh tokens opacos armazenados apenas como hash SHA-256.
- Perfis de usuário `user` e `admin`.
- Catálogo público de filmes.
- Consulta pública de sessões por filme e data.
- Administração de cinemas, salas, assentos, filmes e sessões.
- Promoção de usuários para administrador.
- Reserva autenticada de assentos.
- Cancelamento de reservas com liberação dos assentos.
- Proteção contra dupla reserva por transação e índice único parcial no PostgreSQL.
- Relatórios administrativos de reservas, receita, ocupação e filmes mais vendidos.
- Auto-migration com GORM.
- Ambiente local com PostgreSQL via Docker Compose.

## Stack

- Go 1.26
- Chi Router
- GORM
- PostgreSQL
- JWT v5
- bcrypt
- UUID
- godotenv
- Docker Compose

## Arquitetura

O projeto segue uma arquitetura em camadas:

```text
Handler -> Service -> Repository -> Database
```

Estrutura principal:

```text
cmd/
  api/      # entrada da API HTTP
  seed/     # criação idempotente do usuário admin
internal/
  config/      # carregamento e validação de ambiente
  database/    # conexão com PostgreSQL
  dto/         # objetos auxiliares de entrada/saída
  handler/     # camada HTTP
  middleware/  # autenticação e autorização
  model/       # modelos GORM e migrations
  repository/  # persistência
  service/     # regras de negócio
```

## Variáveis de ambiente

A aplicação carrega automaticamente um arquivo `.env`, se ele existir.

```env
DATABASE_URL=postgres://movie_user:movie_password@localhost:5432/movie_reservation?sslmode=disable
JWT_SECRET=change-me-in-local-dev
PORT=8080
ACCESS_TOKEN_TTL=15m
REFRESH_TOKEN_TTL=168h
SEED_ADMIN_EMAIL=admin@example.com
SEED_ADMIN_PASSWORD=change-me
```

Variáveis obrigatórias para a API:

- `DATABASE_URL`
- `JWT_SECRET`

Variável obrigatória para criar o admin via seed:

- `SEED_ADMIN_PASSWORD`

## Como rodar localmente

Suba o PostgreSQL:

```powershell
docker compose up -d
```

Configure as variáveis no PowerShell:

```powershell
$env:DATABASE_URL="postgres://movie_user:movie_password@localhost:5432/movie_reservation?sslmode=disable"
$env:JWT_SECRET="dev-secret"
$env:SEED_ADMIN_EMAIL="admin@example.com"
$env:SEED_ADMIN_PASSWORD="admin123"
```

Crie o usuário administrador:

```powershell
go run ./cmd/seed
```

Rode a API:

```powershell
go run ./cmd/api
```

A API ficará disponível em:

```text
http://localhost:8080
```

Health check:

```powershell
curl http://localhost:8080/health
```

Resposta esperada:

```json
{"status":"ok"}
```

## Endpoints

### Autenticação

| Método | Rota | Acesso | Descrição |
| --- | --- | --- | --- |
| `POST` | `/auth/signup` | Público | Cria usuário comum |
| `POST` | `/auth/login` | Público | Autentica e retorna tokens |
| `POST` | `/auth/refresh` | Público | Rotaciona refresh token |
| `POST` | `/auth/logout` | Usuário autenticado | Revoga sessão de refresh token |

### Filmes e sessões públicas

| Método | Rota | Acesso | Descrição |
| --- | --- | --- | --- |
| `GET` | `/movies` | Público | Lista filmes |
| `GET` | `/movies/{movieID}` | Público | Detalha um filme |
| `GET` | `/movies/{movieID}/showtimes?date=YYYY-MM-DD` | Público | Lista sessões de um filme na data |

### Sessões e reservas autenticadas

| Método | Rota | Acesso | Descrição |
| --- | --- | --- | --- |
| `GET` | `/showtimes/{showtimeID}/seats` | Usuário autenticado | Lista assentos disponíveis |
| `POST` | `/reservations` | Usuário autenticado | Reserva assentos |
| `GET` | `/reservations` | Usuário autenticado | Lista reservas do usuário |
| `DELETE` | `/reservations/{reservationID}` | Usuário autenticado | Cancela uma reserva |

### Administração

| Método | Rota | Acesso | Descrição |
| --- | --- | --- | --- |
| `POST` | `/admin/theaters` | Admin | Cria cinema |
| `PUT` | `/admin/theaters/{theaterID}` | Admin | Atualiza cinema |
| `DELETE` | `/admin/theaters/{theaterID}` | Admin | Remove cinema |
| `POST` | `/admin/theaters/{theaterID}/screens` | Admin | Cria sala |
| `PUT` | `/admin/screens/{screenID}` | Admin | Atualiza sala |
| `DELETE` | `/admin/screens/{screenID}` | Admin | Remove sala |
| `POST` | `/admin/movies` | Admin | Cria filme |
| `PUT` | `/admin/movies/{movieID}` | Admin | Atualiza filme |
| `DELETE` | `/admin/movies/{movieID}` | Admin | Remove filme |
| `POST` | `/admin/showtimes` | Admin | Cria sessão |
| `PUT` | `/admin/showtimes/{showtimeID}` | Admin | Atualiza sessão |
| `DELETE` | `/admin/showtimes/{showtimeID}` | Admin | Remove sessão |
| `GET` | `/admin/users` | Admin | Lista usuários |
| `PUT` | `/admin/users/{userID}/promote` | Admin | Promove usuário para admin |

### Relatórios administrativos

| Método | Rota | Acesso | Descrição |
| --- | --- | --- | --- |
| `GET` | `/admin/reports/reservations` | Admin | Relatório paginado de reservas |
| `GET` | `/admin/reports/revenue?group_by=movie` | Admin | Receita agrupada por filme |
| `GET` | `/admin/reports/revenue?group_by=showtime` | Admin | Receita agrupada por sessão |
| `GET` | `/admin/reports/occupancy` | Admin | Ocupação das sessões |
| `GET` | `/admin/reports/top-movies?rank_by=reservations` | Admin | Ranking por reservas |
| `GET` | `/admin/reports/top-movies?rank_by=revenue` | Admin | Ranking por receita |

## Segurança e consistência

- Senhas de usuários são armazenadas com bcrypt.
- Refresh tokens nunca são persistidos em texto puro.
- Rotas administrativas exigem JWT válido e role `admin`.
- Reservas usam transação no banco para evitar corrida entre usuários tentando reservar o mesmo assento.
- Um índice único parcial garante que um assento não fique ativo em duas reservas da mesma sessão.
- Cancelamentos preservam histórico e liberam assentos via `released_at`.

## Validação

Com o PostgreSQL ativo e as variáveis configuradas:

```powershell
go test ./...
go vet ./...
go build ./...
```

Em alguns ambientes Windows, pode ser útil configurar um cache local do Go:

```powershell
$env:GOCACHE="$PWD\.gocache"
```

## Observações para portfólio

Este projeto destaca:

- Modelagem relacional com GORM.
- Separação clara entre HTTP, regras de negócio e persistência.
- Autenticação stateless com refresh token revogável.
- Concorrência tratada no nível transacional do banco.
- Endpoints administrativos e relatórios úteis para operação.
- Configuração local reproduzível com Docker Compose.
