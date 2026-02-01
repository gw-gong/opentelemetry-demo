"""
URL configuration for python_server project.
"""
from django.urls import path
from views import call_handler

urlpatterns = [
    path('api/call', call_handler, name='call'),
]
