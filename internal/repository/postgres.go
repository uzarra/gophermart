package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shopspring/decimal"
	"github.com/uzarra/gophermart/internal/model"
	"github.com/uzarra/gophermart/migrations"
)

const (
	insertUser                  = `INSERT INTO users (login, password_hash) VALUES ($1, $2) RETURNING id`
	selectUser                  = `SELECT id, login, password_hash FROM users WHERE login = $1`
	insertOrder                 = `INSERT INTO orders (number, user_id) VALUES ($1, $2) ON CONFLICT (number) DO NOTHING`
	selectOrderOwner            = `SELECT user_id FROM orders WHERE number = $1`
	listOrders                  = `SELECT number, status, accrual, uploaded_at FROM orders WHERE user_id = $1 ORDER BY uploaded_at DESC`
	pendingOrders               = `SELECT number FROM orders WHERE status IN ('NEW', 'PROCESSING') ORDER BY uploaded_at LIMIT $1`
	updateOrderStatusAndAccrual = `UPDATE orders SET status = $2, accrual = $3 WHERE number = $1 AND status NOT IN ('INVALID', 'PROCESSED') RETURNING user_id`
	addUserBalance              = `UPDATE users SET balance = balance + $2 WHERE id = $1`
	selectUserBalance           = `SELECT balance, withdrawn FROM users WHERE id = $1`
	debitUserBalance            = `UPDATE users SET balance = balance - $2, withdrawn = withdrawn + $2 WHERE id = $1 AND balance >= $2`
	insertWithdrawals           = `INSERT INTO withdrawals (user_id, order_number, sum) VALUES ($1, $2, $3)`
	listWithdrawal              = `SELECT order_number, sum, processed_at FROM withdrawals WHERE user_id = $1 ORDER BY processed_at DESC`
)

// PostgresRepo — хранилище пользователей, заказов, баланса и списаний в PostgreSQL.
// Реализует интерфейсы репозиториев пакета service и accrual.Repository.
// Безопасен для конкурентного использования.
type PostgresRepo struct {
	db *sql.DB
}

// GetBalance возвращает текущий остаток и сумму списанных баллов пользователя.
func (p *PostgresRepo) GetBalance(ctx context.Context, userID int64) (model.Balance, error) {
	var balance model.Balance
	err := p.db.QueryRowContext(ctx, selectUserBalance, userID).Scan(&balance.Current, &balance.Withdrawn)
	if err != nil {
		return model.Balance{}, fmt.Errorf("get user balance %d: %w", userID, err)
	}
	return balance, nil
}

// Withdraw атомарно списывает sum баллов с баланса пользователя в счёт заказа number.
// Возвращает model.ErrInsufficientFunds, если баллов недостаточно, и
// model.ErrWithdrawalExists, если списание по этому номеру уже было.
// В обоих случаях баланс не меняется. Безопасен при параллельных вызовах.
func (p *PostgresRepo) Withdraw(ctx context.Context, userID int64, number string, sum decimal.Decimal) error {
	return p.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, debitUserBalance, userID, sum)
		if err != nil {
			return fmt.Errorf("debit user balance: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("debit user balance, rows affected: %w", err)
		}
		if n == 0 {
			return model.ErrInsufficientFunds
		}
		if _, err := tx.ExecContext(ctx, insertWithdrawals, userID, number, sum); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
				return model.ErrWithdrawalExists
			}
			return fmt.Errorf("insert withdrawal %s: %w", number, err)
		}
		return nil
	})
}

// ListWithdrawals возвращает списания пользователя от новых к старым.
// Если списаний нет, возвращает пустой срез без ошибки.
func (p *PostgresRepo) ListWithdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error) {
	rows, err := p.db.QueryContext(ctx, listWithdrawal, userID)
	if err != nil {
		return nil, fmt.Errorf("list withdrawals for user %d: %w", userID, err)
	}
	defer rows.Close()
	var withdrawals []model.Withdrawal
	for rows.Next() {
		var withdrawal model.Withdrawal
		if err = rows.Scan(&withdrawal.OrderNumber, &withdrawal.Sum, &withdrawal.ProcessedAt); err != nil {
			return nil, fmt.Errorf("scan withdrawal for user %d: %w", userID, err)
		}
		withdrawals = append(withdrawals, withdrawal)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate withdrawals for user %d: %w", userID, err)
	}
	return withdrawals, nil
}

// CreateOrder сохраняет новый заказ пользователя в статусе NEW.
// Если номер уже загружен, возвращает model.ErrOrderAlreadyUploaded (тем же
// пользователем) или model.ErrOrderOwnedByAnotherUser (другим).
func (p *PostgresRepo) CreateOrder(ctx context.Context, userID int64, number string) error {
	result, err := p.db.ExecContext(ctx, insertOrder, number, userID)
	if err != nil {
		return fmt.Errorf("insert order: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("insert order, get rows affected: %w", err)
	}
	if n == 1 {
		return nil
	}
	var userIDFromDB int64
	err = p.db.QueryRowContext(ctx, selectOrderOwner, number).Scan(&userIDFromDB)
	if err != nil {
		return fmt.Errorf("insert order, get rows owner: %w", err)
	}
	if userIDFromDB == userID {
		return model.ErrOrderAlreadyUploaded
	}
	return model.ErrOrderOwnedByAnotherUser
}

// ListOrders возвращает заказы пользователя от новых к старым.
// Если заказов нет, возвращает пустой срез без ошибки.
func (p *PostgresRepo) ListOrders(ctx context.Context, userID int64) ([]model.Order, error) {
	rows, err := p.db.QueryContext(ctx, listOrders, userID)
	if err != nil {
		return nil, fmt.Errorf("list orders for user: %d, err:%w", userID, err)
	}
	defer rows.Close()
	var orders []model.Order
	for rows.Next() {
		order := model.Order{}
		accrual := decimal.NullDecimal{}
		if err = rows.Scan(&order.Number, &order.Status, &accrual, &order.UploadedAt); err != nil {
			return nil, fmt.Errorf("scan order by userID %d, err: %w", userID, err)
		}
		if accrual.Valid {
			order.Accrual = &accrual.Decimal
		}
		orders = append(orders, order)
	}
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list orders for user: %d, err:%w", userID, err)
	}
	return orders, nil
}

// PendingOrders возвращает до limit номеров заказов в статусах NEW и PROCESSING,
// начиная с самых старых.
func (p *PostgresRepo) PendingOrders(ctx context.Context, limit int) ([]string, error) {
	rows, err := p.db.QueryContext(ctx, pendingOrders, limit)
	if err != nil {
		return nil, fmt.Errorf("select pending orders limit: %d, err: %w", limit, err)
	}
	defer rows.Close()
	var orders []string
	for rows.Next() {
		var order string
		if err = rows.Scan(&order); err != nil {
			return nil, fmt.Errorf("list pending orders limit: %d, err: %w", limit, err)
		}
		orders = append(orders, order)
	}
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("select pending orders limit: %d, err: %w", limit, err)
	}
	return orders, nil
}

// ApplyAccrual сохраняет результат расчёта для заказа number. Если status равен
// PROCESSED и accrual положителен, сумма атомарно зачисляется на баланс владельца.
// Заказы в окончательном статусе (INVALID, PROCESSED) и неизвестные номера
// не изменяются, поэтому повторный вызов не приводит к двойному начислению.
func (p *PostgresRepo) ApplyAccrual(ctx context.Context, number string, status model.OrderStatus, accrual *decimal.Decimal) error {
	var acc decimal.NullDecimal
	if accrual != nil {
		acc = decimal.NullDecimal{Decimal: *accrual, Valid: true}
	}
	return p.withTx(ctx, func(tx *sql.Tx) error {
		var userID int64
		err := tx.QueryRowContext(ctx, updateOrderStatusAndAccrual, number, string(status), acc).Scan(&userID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("update order %s: %w", number, err)
		}
		if status != model.OrderStatusProcessed || !acc.Valid || !acc.Decimal.IsPositive() {
			return nil
		}
		if _, err = tx.ExecContext(ctx, addUserBalance, userID, acc.Decimal); err != nil {
			return fmt.Errorf("add balance for user %d: %w", userID, err)
		}
		return nil
	})
}

// CreateUser создаёт пользователя и возвращает его идентификатор.
// Если логин занят, возвращает model.ErrLoginTaken.
func (p *PostgresRepo) CreateUser(ctx context.Context, login, passwordHash string) (int64, error) {
	var id int64
	err := p.db.QueryRowContext(ctx, insertUser, login, passwordHash).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
			return 0, model.ErrLoginTaken
		}
		return 0, fmt.Errorf("insert user: %w", err)
	}
	return id, nil
}

// GetUserByLogin возвращает пользователя по логину.
// Если пользователь не найден, возвращает model.ErrInvalidCredentials.
func (p *PostgresRepo) GetUserByLogin(ctx context.Context, login string) (model.User, error) {
	var user model.User
	err := p.db.QueryRowContext(ctx, selectUser, login).Scan(&user.ID, &user.Login, &user.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, model.ErrInvalidCredentials
	}
	if err != nil {
		return model.User{}, fmt.Errorf("select user: %w", err)
	}
	return user, nil
}

// NewPostgresRepo применяет миграции к базе dbURI, открывает пул соединений
// и проверяет подключение. Закрыть репозиторий нужно через Close.
func NewPostgresRepo(ctx context.Context, dbURI string) (*PostgresRepo, error) {
	if err := migrateUp(dbURI); err != nil {
		return nil, err
	}
	db, err := sql.Open("pgx", dbURI)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &PostgresRepo{
		db: db,
	}, nil
}

func (p *PostgresRepo) withTx(ctx context.Context, f func(tx *sql.Tx) error) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := f(tx); err != nil {
		return err
	}
	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func migrateUp(dbURI string) (err error) {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	db, err := sql.Open("pgx", dbURI)
	if err != nil {
		return fmt.Errorf("open postgres for migrations: %w", err)
	}
	driver, err := migratepgx.WithInstance(db, &migratepgx.Config{})
	if err != nil {
		db.Close()
		return fmt.Errorf("create migrate driver: %w", err)
	}
	m, err := migrate.NewWithInstance("iofs", src, "pgx", driver)
	if err != nil {
		driver.Close()
		return fmt.Errorf("init migrate: %w", err)
	}
	defer func() {
		srcErr, dbErr := m.Close()
		if err == nil {
			err = errors.Join(srcErr, dbErr)
		}
	}()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate up: %w", err)
	}
	return nil
}

// Close закрывает пул соединений с базой данных.
func (p *PostgresRepo) Close() error {
	return p.db.Close()
}
