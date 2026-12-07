import {
  fetchCategories,
  fetchProducts,
  fetchProduct,
  createProduct,
  updateProduct,
  deleteProduct,
} from './api.js';
import {
  renderCategorySelect,
  renderLoadingState,
  renderErrorState,
  renderProducts,
  renderPagination,
  renderProductDetails,
} from './render.js';

const CART_STORAGE_KEY = 'catalog_cart_count';
const PAGE_LIMIT = 6;
const SEARCH_DEBOUNCE_MS = 300;

const state = {
  categoryId: '',
  minPrice: '',
  maxPrice: '',
  search: '',
  page: 1,
  limit: PAGE_LIMIT,
  activeProduct: null,
  editingId: null,
};

let memoryCartCount = 0;
let loadSeq = 0;
let searchTimer = null;

const dom = {
  cartCount: document.getElementById('cart-count'),
  clearCartBtn: document.getElementById('clear-cart-btn'),
  addProductBtn: document.getElementById('add-product-btn'),
  filterForm: document.getElementById('filter-form'),
  filterSearch: document.getElementById('filter-search'),
  filterCategory: document.getElementById('filter-category'),
  filterMinPrice: document.getElementById('filter-min-price'),
  filterMaxPrice: document.getElementById('filter-max-price'),
  resetFiltersBtn: document.getElementById('reset-filters-btn'),
  statusBanner: document.getElementById('status-banner'),
  resultsSummary: document.getElementById('results-summary'),
  productGrid: document.getElementById('product-grid'),
  pagination: document.getElementById('pagination'),
  detailsDialog: document.getElementById('details-dialog'),
  detailsTitle: document.getElementById('details-title'),
  detailsBody: document.getElementById('details-body'),
  detailsCartBtn: document.getElementById('details-cart-btn'),
  detailsEditBtn: document.getElementById('details-edit-btn'),
  detailsDeleteBtn: document.getElementById('details-delete-btn'),
  formDialog: document.getElementById('form-dialog'),
  formDialogTitle: document.getElementById('form-dialog-title'),
  productForm: document.getElementById('product-form'),
  formError: document.getElementById('form-error'),
  productName: document.getElementById('product-name'),
  productCategory: document.getElementById('product-category'),
  productPrice: document.getElementById('product-price'),
  productStock: document.getElementById('product-stock'),
  productDescription: document.getElementById('product-description'),
};

function showBanner(message, isError = false) {
  dom.statusBanner.textContent = message;
  dom.statusBanner.className = isError ? 'banner banner-error' : 'banner';
  dom.statusBanner.hidden = false;
}

function hideBanner() {
  dom.statusBanner.hidden = true;
}

function hasActiveFilters() {
  return Boolean(state.categoryId || state.minPrice !== '' || state.maxPrice !== '' || state.search);
}

// localStorage может быть недоступен в приватном режиме, поэтому держим запасное значение в памяти.
function getCartCount() {
  try {
    const raw = Number.parseInt(localStorage.getItem(CART_STORAGE_KEY) || '0', 10);
    return Number.isFinite(raw) && raw >= 0 ? raw : 0;
  } catch {
    return memoryCartCount;
  }
}

function setCartCount(count) {
  const safe = Math.max(0, count);
  memoryCartCount = safe;
  try {
    localStorage.setItem(CART_STORAGE_KEY, String(safe));
  } catch {
    // Игнорируем отказ хранилища, счётчик остаётся в памяти до перезагрузки страницы.
  }
  dom.cartCount.textContent = String(safe);
}

function addToCart(product) {
  if (product.stock <= 0) return;
  setCartCount(getCartCount() + 1);
  showBanner(`Товар «${product.name}» добавлен в корзину.`);
}

function resetFilters() {
  clearTimeout(searchTimer);
  dom.filterForm.reset();
  state.categoryId = '';
  state.minPrice = '';
  state.maxPrice = '';
  state.search = '';
  state.page = 1;
  loadProducts();
}

async function loadProducts() {
  // Номер запроса отбрасывает устаревшие ответы при быстром вводе в поиск или кликах по страницам.
  const currentSeq = ++loadSeq;
  hideBanner();
  dom.productGrid.setAttribute('aria-busy', 'true');
  dom.resultsSummary.textContent = 'Загружаем товары...';
  renderLoadingState(dom.productGrid);

  try {
    const data = await fetchProducts(state);
    if (currentSeq !== loadSeq) return;

    // После удаления последнего товара на странице возвращаемся на актуальную последнюю страницу.
    if (data.items.length === 0 && state.page > 1 && data.total_pages > 0) {
      state.page = data.total_pages;
      await loadProducts();
      return;
    }

    dom.resultsSummary.textContent = `Найдено товаров: ${data.total}`;
    renderProducts(dom.productGrid, data.items, {
      hasFilters: hasActiveFilters(),
      onDetails: openDetailsModal,
      onAddToCart: addToCart,
      onResetFilters: resetFilters,
    });
    renderPagination(
      dom.pagination,
      { page: data.page, totalPages: data.total_pages },
      (nextPage) => {
        state.page = nextPage;
        loadProducts();
      }
    );
  } catch (err) {
    if (currentSeq !== loadSeq) return;
    dom.resultsSummary.textContent = 'Ошибка загрузки';
    dom.pagination.replaceChildren();
    renderErrorState(dom.productGrid, err.message, loadProducts);
  } finally {
    if (currentSeq === loadSeq) {
      dom.productGrid.removeAttribute('aria-busy');
    }
  }
}

async function openDetailsModal(id) {
  try {
    const product = await fetchProduct(id);
    state.activeProduct = product;
    dom.detailsTitle.textContent = product.name;
    renderProductDetails(dom.detailsBody, product);
    dom.detailsCartBtn.disabled = product.stock <= 0;
    dom.detailsDialog.showModal();
  } catch (err) {
    showBanner(err.message, true);
  }
}

function openFormModal(product = null) {
  dom.formError.hidden = true;
  if (product) {
    state.editingId = product.id;
    dom.formDialogTitle.textContent = 'Редактирование товара';
    dom.productName.value = product.name;
    dom.productCategory.value = String(product.category_id);
    dom.productPrice.value = String(product.price);
    dom.productStock.value = String(product.stock);
    dom.productDescription.value = product.description || '';
  } else {
    state.editingId = null;
    dom.formDialogTitle.textContent = 'Новый товар';
    dom.productForm.reset();
    dom.productPrice.value = '0';
    dom.productStock.value = '1';
  }
  dom.formDialog.showModal();
}

function validateFormPayload() {
  const name = dom.productName.value.trim();
  const categoryId = Number.parseInt(dom.productCategory.value, 10);
  const price = Number(dom.productPrice.value);
  const stock = Number(dom.productStock.value);
  const description = dom.productDescription.value.trim();

  if (!name) return { error: 'Введите название товара.' };
  if (!Number.isInteger(categoryId) || categoryId <= 0) return { error: 'Выберите категорию.' };
  if (dom.productPrice.value === '' || !Number.isFinite(price) || price < 0) {
    return { error: 'Цена должна быть неотрицательным числом.' };
  }
  if (dom.productStock.value === '' || !Number.isInteger(stock) || stock < 0) {
    return { error: 'Остаток должен быть целым неотрицательным числом.' };
  }

  return {
    payload: {
      category_id: categoryId,
      name,
      price,
      stock,
      description,
    },
  };
}

function formatApiError(err) {
  if (!err?.fields) return err?.message || 'Ошибка сохранения товара.';
  const details = Object.values(err.fields).filter(Boolean);
  return details.length ? `${err.message}: ${details.join('; ')}.` : err.message;
}

function bindEvents() {
  // Задержка 300 мс не отправляет запрос на каждую нажатую клавишу.
  dom.filterSearch.addEventListener('input', () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      state.search = dom.filterSearch.value.trim();
      state.page = 1;
      loadProducts();
    }, SEARCH_DEBOUNCE_MS);
  });

  dom.filterForm.addEventListener('submit', (e) => {
    e.preventDefault();
    clearTimeout(searchTimer);

    const minVal = dom.filterMinPrice.value.trim();
    const maxVal = dom.filterMaxPrice.value.trim();
    if (minVal !== '' && maxVal !== '' && Number(minVal) > Number(maxVal)) {
      showBanner('Минимальная цена не может быть больше максимальной.', true);
      return;
    }
    state.categoryId = dom.filterCategory.value;
    state.minPrice = minVal;
    state.maxPrice = maxVal;
    state.search = dom.filterSearch.value.trim();
    state.page = 1;
    loadProducts();
  });

  dom.resetFiltersBtn.addEventListener('click', resetFilters);

  dom.clearCartBtn.addEventListener('click', () => {
    setCartCount(0);
    showBanner('Корзина очищена.');
  });

  dom.addProductBtn.addEventListener('click', () => openFormModal(null));

  dom.detailsCartBtn.addEventListener('click', () => {
    if (state.activeProduct) addToCart(state.activeProduct);
  });

  dom.detailsEditBtn.addEventListener('click', () => {
    if (!state.activeProduct) return;
    const product = state.activeProduct;
    dom.detailsDialog.close();
    openFormModal(product);
  });

  dom.detailsDeleteBtn.addEventListener('click', async () => {
    if (!state.activeProduct) return;
    const product = state.activeProduct;
    if (!window.confirm(`Удалить товар «${product.name}»?`)) return;

    try {
      await deleteProduct(product.id);
      dom.detailsDialog.close();
      state.activeProduct = null;
      await loadProducts();
      showBanner(`Товар «${product.name}» удалён.`);
    } catch (err) {
      showBanner(err.message, true);
    }
  });

  dom.productForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    const { payload, error } = validateFormPayload();
    if (error) {
      dom.formError.textContent = error;
      dom.formError.hidden = false;
      return;
    }

    try {
      let successMessage = '';
      if (state.editingId) {
        await updateProduct(state.editingId, payload);
        successMessage = 'Товар обновлён.';
      } else {
        await createProduct(payload);
        state.page = 1;
        successMessage = 'Товар добавлен.';
      }
      dom.formDialog.close();
      await loadProducts();
      showBanner(successMessage);
    } catch (err) {
      dom.formError.textContent = formatApiError(err);
      dom.formError.hidden = false;
    }
  });

  for (const btn of document.querySelectorAll('[data-close-dialog]')) {
    btn.addEventListener('click', () => {
      btn.closest('dialog')?.close();
    });
  }

  // Закрываем диалог по клику на затемнённую подложку вне содержимого окна.
  for (const dialog of [dom.detailsDialog, dom.formDialog]) {
    dialog.addEventListener('click', (e) => {
      if (e.target === dialog) dialog.close();
    });
  }
}

async function init() {
  setCartCount(getCartCount());
  bindEvents();
  try {
    const categories = await fetchCategories();
    renderCategorySelect(dom.filterCategory, categories, true);
    renderCategorySelect(dom.productCategory, categories, false);
  } catch (err) {
    showBanner(err.message, true);
  }
  await loadProducts();
}

init();
