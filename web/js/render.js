const priceFormatter = new Intl.NumberFormat('ru-RU', {
  style: 'currency',
  currency: 'RUB',
  maximumFractionDigits: 2,
});

export function formatPrice(value) {
  return priceFormatter.format(value);
}

// Весь динамический DOM собираем через createElement и textContent для защиты от XSS.
function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

export function renderCategorySelect(selectEl, categories, includeAllOption) {
  const fragment = document.createDocumentFragment();
  if (includeAllOption) {
    const allOpt = el('option', '', 'Все категории');
    allOpt.value = '';
    fragment.appendChild(allOpt);
  }
  for (const cat of categories) {
    const opt = el('option', '', cat.name);
    opt.value = String(cat.id);
    fragment.appendChild(opt);
  }
  selectEl.replaceChildren(fragment);
}

export function renderLoadingState(container) {
  const box = el('div', 'state-box');
  box.appendChild(el('p', '', 'Загружаем список товаров...'));
  container.replaceChildren(box);
}

export function renderErrorState(container, message, onRetry) {
  const box = el('div', 'state-box state-box-error');
  box.setAttribute('role', 'alert');
  box.appendChild(el('p', '', message || 'Не удалось загрузить каталог товаров.'));

  const retryBtn = el('button', 'btn btn-primary btn-sm', 'Повторить загрузку');
  retryBtn.type = 'button';
  retryBtn.addEventListener('click', onRetry);
  box.appendChild(retryBtn);

  container.replaceChildren(box);
}

export function renderProducts(container, items, { hasFilters, onDetails, onAddToCart, onResetFilters }) {
  if (!items.length) {
    const box = el('div', 'state-box');
    const text = hasFilters
      ? 'По выбранным фильтрам ничего не найдено. Попробуйте изменить запрос или сбросить ограничения.'
      : 'В каталоге пока нет товаров. Добавьте первый товар кнопкой «Добавить товар» в шапке.';
    box.appendChild(el('p', '', text));

    if (hasFilters && onResetFilters) {
      const resetBtn = el('button', 'btn btn-ghost btn-sm', 'Сбросить фильтры');
      resetBtn.type = 'button';
      resetBtn.addEventListener('click', onResetFilters);
      box.appendChild(resetBtn);
    }

    container.replaceChildren(box);
    return;
  }

  const fragment = document.createDocumentFragment();
  for (const product of items) {
    const card = el('article', 'card');

    card.appendChild(el('span', 'card-category', product.category_name));
    card.appendChild(el('h3', 'card-title', product.name));
    card.appendChild(el('div', 'card-price', formatPrice(product.price)));

    const inStock = product.stock > 0;
    const stockText = inStock ? `В наличии: ${product.stock} шт.` : 'Нет в наличии';
    card.appendChild(el('div', inStock ? 'card-stock' : 'card-stock out', stockText));

    const actions = el('div', 'card-actions');

    const detailsBtn = el('button', 'btn btn-ghost btn-sm', 'Подробнее');
    detailsBtn.type = 'button';
    detailsBtn.setAttribute('aria-label', `Подробнее о товаре ${product.name}`);
    detailsBtn.addEventListener('click', () => onDetails(product.id));

    const cartBtn = el('button', 'btn btn-primary btn-sm', 'В корзину');
    cartBtn.type = 'button';
    cartBtn.disabled = !inStock;
    cartBtn.setAttribute('aria-label', `Добавить ${product.name} в корзину`);
    cartBtn.addEventListener('click', () => onAddToCart(product));

    actions.append(detailsBtn, cartBtn);
    card.appendChild(actions);
    fragment.appendChild(card);
  }

  container.replaceChildren(fragment);
}

export function renderPagination(container, { page, totalPages }, onPageChange) {
  if (totalPages <= 1) {
    container.replaceChildren();
    return;
  }

  const fragment = document.createDocumentFragment();

  const prevBtn = el('button', 'btn btn-ghost btn-sm', 'Назад');
  prevBtn.type = 'button';
  prevBtn.disabled = page <= 1;
  prevBtn.setAttribute('aria-label', 'Предыдущая страница');
  prevBtn.addEventListener('click', () => onPageChange(page - 1));
  fragment.appendChild(prevBtn);

  for (let p = 1; p <= totalPages; p += 1) {
    const pageBtn = el('button', 'btn btn-ghost btn-sm page-btn', String(p));
    pageBtn.type = 'button';
    if (p === page) {
      pageBtn.setAttribute('aria-current', 'page');
      pageBtn.disabled = true;
    } else {
      pageBtn.setAttribute('aria-label', `Страница ${p}`);
      pageBtn.addEventListener('click', () => onPageChange(p));
    }
    fragment.appendChild(pageBtn);
  }

  const nextBtn = el('button', 'btn btn-ghost btn-sm', 'Вперёд');
  nextBtn.type = 'button';
  nextBtn.disabled = page >= totalPages;
  nextBtn.setAttribute('aria-label', 'Следующая страница');
  nextBtn.addEventListener('click', () => onPageChange(page + 1));
  fragment.appendChild(nextBtn);

  container.replaceChildren(fragment);
}

export function renderProductDetails(container, product) {
  const list = el('dl', 'details-list');

  const rows = [
    ['Категория', product.category_name],
    ['Цена', formatPrice(product.price)],
    ['Остаток', product.stock > 0 ? `${product.stock} шт.` : 'Нет в наличии'],
  ];

  for (const [label, value] of rows) {
    const row = el('div', 'details-row');
    row.append(el('dt', '', label), el('dd', '', value));
    list.appendChild(row);
  }

  const desc = el(
    'p',
    'details-desc',
    product.description ? product.description : 'Описание отсутствует.'
  );

  container.replaceChildren(list, desc);
}
