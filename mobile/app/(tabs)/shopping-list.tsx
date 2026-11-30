import { useState, useEffect } from 'react';
import { View, Text, FlatList, TouchableOpacity, TextInput } from 'react-native';
import { Check, Plus, Trash2, WifiOff } from 'lucide-react-native';
import { storage } from '../../services/storage';
import type { ShoppingListItem } from '../../types';

const INITIAL_ITEMS: ShoppingListItem[] = [
  { id: '1', product_name: 'Arroz Branco Tipo 1 (5kg)', quantity: 1, unit: 'pct', is_checked: false },
  { id: '2', product_name: 'Feijão Carioca (1kg)', quantity: 2, unit: 'pct', is_checked: false },
  { id: '3', product_name: 'Leite Integral (1L)', quantity: 6, unit: 'cx', is_checked: false },
  { id: '4', product_name: 'Café Torrado e Moído (500g)', quantity: 2, unit: 'pct', is_checked: true },
];

export default function ShoppingListScreen() {
  const [items, setItems] = useState<ShoppingListItem[]>([]);
  const [newItemName, setNewItemName] = useState('');

  useEffect(() => {
    async function loadOfflineList() {
      const cached = await storage.getOfflineShoppingList<ShoppingListItem[]>();
      if (cached && cached.length > 0) {
        setItems(cached);
      } else {
        setItems(INITIAL_ITEMS);
        storage.setOfflineShoppingList(INITIAL_ITEMS);
      }
    }
    loadOfflineList();
  }, []);

  const toggleItem = (id: string) => {
    const updated = items.map((item) =>
      item.id === id ? { ...item, is_checked: !item.is_checked } : item
    );
    setItems(updated);
    storage.setOfflineShoppingList(updated);
  };

  const addItem = () => {
    if (!newItemName.trim()) return;
    const newItem: ShoppingListItem = {
      id: Date.now().toString(),
      product_name: newItemName.trim(),
      quantity: 1,
      unit: 'un',
      is_checked: false,
    };
    const updated = [newItem, ...items];
    setItems(updated);
    storage.setOfflineShoppingList(updated);
    setNewItemName('');
  };

  const removeItem = (id: string) => {
    const updated = items.filter((item) => item.id !== id);
    setItems(updated);
    storage.setOfflineShoppingList(updated);
  };

  const checkedCount = items.filter((i) => i.is_checked).length;

  return (
    <View className="flex-1 bg-dark-900 px-4 pt-4">
      {/* Banner de Modo Offline */}
      <View className="bg-dark-800/80 border border-dark-700 rounded-xl p-3 mb-4 flex-row items-center justify-between">
        <View className="flex-row items-center">
          <WifiOff size={16} color="#10b981" />
          <Text className="text-slate-300 text-xs ml-2 font-medium">
            Modo Supermercado Offline Ativo
          </Text>
        </View>
        <Text className="text-emerald-400 text-xs font-bold">
          {checkedCount}/{items.length} no carrinho
        </Text>
      </View>

      {/* Input de Adicionar Item Rápido */}
      <View className="flex-row items-center mb-4">
        <TextInput
          value={newItemName}
          onChangeText={setNewItemName}
          placeholder="Ex: Azeite Extra Virgem (500ml)"
          placeholderTextColor="#64748b"
          className="flex-1 bg-dark-800 border border-dark-700 text-white rounded-xl px-4 py-3 text-sm mr-2"
          onSubmitEditing={addItem}
        />
        <TouchableOpacity
          onPress={addItem}
          className="bg-emerald-500 w-12 h-12 rounded-xl items-center justify-center"
        >
          <Plus size={22} color="#ffffff" />
        </TouchableOpacity>
      </View>

      {/* Lista de Itens */}
      <FlatList
        data={items}
        keyExtractor={(item) => item.id}
        renderItem={({ item }) => (
          <View
            className={`border rounded-xl p-3.5 mb-2.5 flex-row items-center justify-between ${
              item.is_checked
                ? 'bg-dark-800/40 border-dark-700/40 opacity-60'
                : 'bg-dark-800 border-dark-700'
            }`}
          >
            <TouchableOpacity
              onPress={() => toggleItem(item.id)}
              className="flex-row items-center flex-1 mr-2"
            >
              <View
                className={`w-6 h-6 rounded-lg border items-center justify-center mr-3 ${
                  item.is_checked
                    ? 'bg-emerald-500 border-emerald-500'
                    : 'border-slate-600 bg-dark-900'
                }`}
              >
                {item.is_checked && <Check size={14} color="#ffffff" />}
              </View>
              <View className="flex-1">
                <Text
                  className={`text-base font-medium ${
                    item.is_checked ? 'line-through text-slate-500' : 'text-slate-100'
                  }`}
                >
                  {item.product_name}
                </Text>
                <Text className="text-slate-500 text-xs">
                  {item.quantity} {item.unit}
                </Text>
              </View>
            </TouchableOpacity>

            <TouchableOpacity onPress={() => removeItem(item.id)} className="p-2">
              <Trash2 size={16} color="#ef4444" />
            </TouchableOpacity>
          </View>
        )}
      />
    </View>
  );
}
