# ДЗ 1: VM + dokku + CI/CD через GitHub (10 баллов, дедлайн 30.09)

## Задание
1. Развернуть VM (советуют multipass, на macOS при проблемах lima: https://github.com/lima-vm/lima)
2. Настроить dokku
3. Добавить pipeline деплоя через GitHub

## Настройка GitHub
1. Создать репозиторий
2. Залить код с занятия (https://github.com/yulyaaamih/demo-app-for-dokku)
3. Настроить раннер: Repository → Settings → Actions → Runners → New self-hosted runner,
   выбрать архитектуру и ОС, выполнить команды на VM
4. Сгенерировать ssh-ключ на VM: `ssh-keygen -t ed25519 -f ~/.ssh/id_rsa -N ""`
5. Добавить юзера раннера в dokku: `cat ~/.ssh/id_rsa.pub | sudo dokku ssh-keys:add gh-runner`
6. Написать workflow

## Команды с пары (9.09)
```bash
# на хосте
ssh-keygen -t ed25519 -C "your.name@mail.ru"

# на VM
wget -NP . https://dokku.com/bootstrap.sh
sudo DOKKU_TAG=v0.38.27 bash bootstrap.sh
dokku domains:set-global dokku.me
PUBLIC_KEY="<your public key host pc>"
sudo echo "$PUBLIC_KEY" | sudo dokku ssh-keys:add admin
sudo dokku plugin:install https://github.com/dokku/dokku-redis.git
dokku apps:create demo-app
dokku redis:create demo-app-redis
dokku redis:link demo-app-redis demo-app

# в репо с приложением
git remote add dokku dokku@<IP>:demo-app
git push dokku master
```

## Заметка
С учётом штрафа за просрочку ДЗ 1 сейчас стоит почти 0 баллов. Делать его стоит только как основу для ДЗ 4:
workflow из него можно переиспользовать.
