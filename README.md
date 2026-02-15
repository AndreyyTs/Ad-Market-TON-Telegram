# Ad Market - Telegram Advertising Marketplace with TON Blockchain

**🇷🇺 [Русская версия](README.ru.md)**

Decentralized platform for placing advertisements in Telegram channels using escrow contracts on the TON blockchain. The platform connects advertisers and Telegram channel owners, ensuring secure transactions through smart contracts.

📺 **Telegram channel:** [@ad_contest](https://t.me/ad_contest) - platform demo videos, smart contract descriptions, and future development ideas

## ⚠️ IMPORTANT

**All transactions are implemented through smart contracts on the TON blockchain.** This means:

- 💰 **Finances are managed deterministically by the blockchain** - all payments, escrow, and payouts occur automatically through smart contracts without intermediaries
- 🔒 **Full transparency** - all transactions are recorded on the blockchain and available for verification
- 🛡️ **Security** - funds are stored in escrow contracts until deal conditions are met
- ⚡ **Determinism** - operation logic is guaranteed by smart contract code and cannot be arbitrarily changed

This is the platform's key advantage - all financial operations occur directly between participants through the blockchain, ensuring maximum security and trust.

## 🧪 Test Version

Try the platform right now:

- 🌐 **Website:** [https://adton.ru/](https://adton.ru/) (testnet only for now)
- 🤖 **Telegram bot:** [@ad_marketplace_bot](https://t.me/ad_marketplace_bot)

**Note:** The test version uses the TON testnet blockchain, so all transactions do not require real funds.

## 🎯 Key Features

### For Advertisers
- 📝 **Create post drafts** via Telegram bot
- 💼 **Manage advertising campaigns** through web interface
- 🔐 **Authentication via TON Connect** (TON wallet support)
- 💰 **Create posts with pricing** and channel selection
- 📊 **Track post and contract statuses**
- 🔄 **Manage deals**: payment, confirmation, cancellation

### For Channel Owners
- 📺 **Register channels** via Telegram bot
- ✅ **Approve/reject** advertising posts
- 📈 **Manage channel settings** (prices, publication duration)
- 💵 **Automatic payment receipt** through escrow contracts
- 🔍 **Admin rights verification** in channels

### Technical Features
- 🤖 **Telegram bot** for channel and draft management
- 🌐 **Telegram Mini App** (web interface) for full functionality
- ⛓️ **TON smart contracts** for secure escrow transactions
- 🔒 **JWT authentication** based on TON wallets
- 📸 **Media group support** (multiple photos in one post)
- ⏰ **Automatic post publishing** on schedule
- 🛡️ **Dispute resolution system** through incidents

## 🗺️ Roadmap

### ✅ Implemented

#### Core Functionality
- ✅ **Telegram bot** with full management functionality
  - Create and manage post drafts
  - Register and manage channels
  - Link TON wallets
  - Send drafts to channel owners
- ✅ **Web interface (Telegram Mini App)**
  - Full-featured UI for platform work
  - TON Connect integration
  - Manage posts, channels, and contracts
- ✅ **TON Connect authentication**
  - Support for all popular TON wallets
  - JWT tokens based on wallet addresses
  - Secure user verification
- ✅ **Escrow contract system**
  - Deal smart contract generation on TON
  - Automatic payment management
  - Incident and dispute resolution support
- ✅ **Post management**
  - Create posts from drafts
  - Full post lifecycle (offer → approval → payment → publication → completion)
  - Post cancellation at different stages
- ✅ **Automatic publishing**
  - Scheduled post publishing
  - Media group support (multiple photos)
  - Automatic deletion after expiration
- ✅ **Channel management**
  - Channel registration via bot
  - Admin rights verification in channels
  - Price and publication duration settings
  - Channel statistics viewing
- ✅ **REST API**
  - Complete set of endpoints for all operations
  - Post filtering and sorting
  - User and wallet management
- ✅ **PostgreSQL database**
  - Complete data schema
  - Database migrations
  - Optimized queries
- ✅ **Status system**
  - Detailed tracking of post and contract statuses
  - Handling all possible scenarios
- ✅ **Deployment and infrastructure**
  - Scripts for automatic deployment
  - SSL certificate setup
  - Docker support for database
  - Systemd service for production

### 🚧 In Development

- 🔄 **Telegram notifications**
  - Push notifications about post statuses
  - Reminders about important events
  - Notifications about new offers
- 🔄 **Extended statistics**
  - Analytics for advertisers
  - View and engagement statistics
  - Advertising effectiveness reports
- 🔄 **Web interface improvements**
  - Responsive design for mobile devices
  - Dark theme
  - Improved navigation
- 🔄 **Enhanced protection via Telegram initData**
  - User verification through Telegram initData
  - Signing secret with user's wallet for additional security
  - Two-factor authentication (Telegram + TON wallet)
- 🔄 **More complex smart contract with master contract**
  - Architecture with master contract for managing deal contracts
  - Centralized management of all deals through one contract
  - Improved scalability and efficiency
- 🔄 **In-chain first approach**
  - Priority of blockchain data over off-chain data
  - Minimizing dependence on centralized servers
  - Decentralized data validation
- 🔄 **Extended channel matching system**
  - Smart channel recommendation algorithms
  - Multi-criteria filtering
  - Personalized offers for advertisers
- 🔄 **Business logic refinement**
  - Optimization of advertising placement processes
  - Improved user experience
  - Detailed refinement of all business scenarios

---

## 🏗️ Project Architecture

```
ad_market/
├── cmd/
│   └── server/
│       └── main.go              # Application entry point
├── internal/
│   ├── auth/                    # JWT authentication
│   ├── bot/                     # Telegram bot
│   │   ├── bot.go               # Main bot logic
│   │   ├── handlers.go          # Command and message handlers
│   │   ├── posts.go             # Post publishing
│   │   ├── drafts.go            # Draft management
│   │   ├── jobs.go              # Background tasks
│   │   └── ...
│   ├── database/                # PostgreSQL operations
│   │   ├── database.go          # Database connection
│   │   ├── posts.go             # Post operations
│   │   ├── channels.go          # Channel operations
│   │   ├── contracts.go        # Contract operations
│   │   └── drafts.go            # Draft operations
│   ├── handlers/                # HTTP API handlers
│   │   ├── auth.go              # Authentication
│   │   ├── posts.go             # Post management
│   │   ├── channels.go          # Channel management
│   │   ├── contracts.go         # Contract operations
│   │   └── drafts.go            # Draft management
│   ├── middleware/              # HTTP middleware
│   │   ├── auth.go              # JWT verification
│   │   └── cors.go              # CORS settings
│   ├── models/                  # Data models
│   ├── server/                  # Server configuration
│   ├── static/                  # Static files (embedded)
│   │   ├── index.html           # Web interface (Telegram Mini App)
│   │   ├── tonconnect-manifest.json
│   │   └── icon.png
│   └── ton/                     # TON blockchain operations
│       └── deal_contract.go    # Deal contract generation
├── migrations/                  # SQL migrations
├── scripts/                     # Deployment and management scripts
│   ├── deploy.sh               # VPS deployment
│   ├── setup-ssl.sh            # SSL setup
│   ├── docker-db.sh            # PostgreSQL Docker management
│   └── ...
├── init.db.sql                  # Database schema initialization
├── docker-compose.yml           # Docker Compose for database
└── go.mod                       # Go dependencies
```

## 🚀 Quick Start

### Requirements

- **Go** 1.24+ (or 1.21+)
- **PostgreSQL** 12+ (can use Docker)
- **Telegram Bot Token** (get from [@BotFather](https://t.me/BotFather))
- **SSL certificates** (for production, can use Let's Encrypt)

### Installation

1. **Clone the repository:**
```bash
git clone <repository-url>
cd ad_market
```

2. **Install dependencies:**
```bash
go mod download
```

3. **Configure environment variables:**
Create a `.env` file in the project root:
```bash
# Database
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=your_password
DB_NAME=ad_market
DB_SSLMODE=disable

# Telegram bot
TELEGRAM_BOT_TOKEN=your_bot_token

# TON API (for TON blockchain operations)
TONAPI_TOKEN=your_tonapi_token
TONAPI_BASE_URL=https://testnet.tonapi.io

# Mediator for dispute resolution
MEDIATOR_ADDRESS=your_mediator_address
MEDIATOR_PRIVATE_KEY=your_mediator_private_key

# Server
PORT=8080
DOMAIN=yourdomain.com

# SSL
SSL_CERT=/path/to/cert.pem
SSL_KEY=/path/to/key.pem
```

4. **Set up the database:**
```bash
# Use Docker for quick start
./scripts/docker-db.sh start

# Or create DB manually and run:
psql -U postgres -d ad_market -f init.db.sql
```

5. **Start the server:**
```bash
# Local development
go run ./cmd/server/main.go

# Or use the script
./scripts/start-server.sh
```

The server will start on `http://localhost:8080` (or HTTPS if certificates are configured).

## 📱 Usage

### Telegram Bot

1. Find your bot in Telegram
2. Send the `/start` command
3. Choose a mode:
   - **Advertiser** - create and manage drafts
   - **Channel owner** - manage channels
   - **Link wallet** - link TON wallet

### Web Interface (Telegram Mini App)

1. Open the bot in Telegram
2. Click the web app button or follow the link
3. Connect wallet via TON Connect
4. Use the interface to:
   - View and create posts
   - Manage channels
   - Work with contracts

## 🔌 API Endpoints

### Authentication

- `POST /api/auth/payload` - Generate payload for TON Connect
- `POST /api/auth/verify` - Verify wallet and get JWT token
- `GET /api/auth/check` - Check token validity
- `POST /api/auth/secret` - Get secret key for wallet connection
- `GET /api/wallet/users` - Get list of wallet users
- `POST /api/wallet/users/ban` - Ban user

### Drafts

- `GET /drafts_posts` - Get user drafts

### Channels

- `GET /mychannels` - Get user channels
- `GET /externalchannels` - Get external channels for advertising

### Posts

- `POST /posts` - Create post from draft
- `GET /myposts` - Get user posts (with filters)
- `POST /posts/cancel/{id}` - Cancel post by advertiser
- `POST /posts/approve/{id}` - Approve post by channel owner
- `POST /posts/pay/{id}` - Pay contract by advertiser
- `POST /posts/confirm/{id}` - Confirm contract by channel owner
- `POST /posts/send-draft/{id}` - Send draft to channel owner

### Contracts

- `POST /contracts/generate-deploy/{post_id}` - Generate URL for contract deployment
- `POST /contracts/confirm/{post_id}` - Confirm contract after deployment
- `GET /contracts/check-status/{post_id}` - Check contract status
- `GET /contracts/post/{post_id}` - Get contract by post ID
- `GET /contracts/data/{contract_address}` - Get contract data

All API endpoints (except authentication) require a JWT token in the `Authorization: Bearer <token>` header.

## 🔐 Security

- **JWT tokens** for user authentication
- **TON Connect** for secure wallet connection
- **Escrow contracts** on TON blockchain for secure payments
- **CORS middleware** for protection against cross-site requests
- **Data validation** at all application levels

## 🗄️ Database

The project uses PostgreSQL with the following schema:

- **users** - users (advertisers and channel owners)
- **user_wallets** - user-TON wallet relationships
- **channels** - Telegram channels
- **user_channels** - user-channel relationships
- **drafts_posts** - post drafts
- **posts** - created posts
- **deal_contracts** - smart contract information

Detailed schema in `init.db.sql` file.

## 🚢 VPS Deployment

### 1. SSL Certificate Setup

```bash
chmod +x scripts/setup-ssl.sh
./scripts/setup-ssl.sh
```

**Important:** Make sure the domain points to the server IP and port 80 is free.

### 2. Application Deployment

```bash
chmod +x scripts/deploy.sh
./scripts/deploy.sh
```

The script will automatically:
- Build the Go application
- Configure capabilities to work on port 443 without root
- Create systemd service
- Start the application

### 3. Service Management

```bash
# Check status
sudo systemctl status ad-market

# View logs
sudo journalctl -u ad-market -f

# Restart
sudo systemctl restart ad-market

# Stop
sudo systemctl stop ad-market
```

## 📝 License

GPL v3
